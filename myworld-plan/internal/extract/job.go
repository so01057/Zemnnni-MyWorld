package extract

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/oklog/ulid/v2"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

/*
start works on the extraction in the background. The work outlives the request that asked for it.
A panic ends this work only: in the calls it is a failure like any other (tried), elsewhere the
row stays PENDING until FailStale fails it.
*/
func (s *Service) start(ctx context.Context, id string) {
	ctx = context.WithoutCancel(ctx)
	s.queued.Store(id, true)
	s.jobs.Go(func() {
		defer func() {
			if p := recover(); p != nil {
				logPanic(ctx, id, p)
			}
		}()
		s.work(ctx, id)
	})
}

/* logPanic logs where the work broke. The panic's own text is left out: it may quote the material. */
func logPanic(ctx context.Context, id string, p any) {
	slog.ErrorContext(ctx, "[ExtractService] 뽑는 중 예상하지 못한 오류", "id", id, "type", fmt.Sprintf("%T", p), "stack", string(debug.Stack()))
}

/* outcome is what one try came to, for the log: counts and codes only. */
type outcome struct {
	items        []Candidate
	dropped      int
	transcript   *string
	inputTokens  int
	outputTokens int
}

/*
work is one try. It waits for one of the Running slots, marks the try's start, reads the source,
has a voice memo transcribed, asks the model once and stores the candidates. Nothing is tried a
second time: a failure is stored with its code and the person decides. The try's start time is
its ticket: when the row has been failed as abandoned, retried or deleted meanwhile, finish and
fail find another time there and change nothing.
*/
func (s *Service) work(ctx context.Context, id string) {
	s.slots <- struct{}{}
	defer func() { <-s.slots }()
	began := time.Now()
	started := platform.Now()
	x, err := s.begin(ctx, id, started)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.ErrorContext(ctx, "[ExtractService] 뽑기를 시작하지 못함", "id", id, "error", err)
		}
		return
	}
	out, err := s.tried(ctx, x)
	status, code := StatusReady, ""
	if err != nil {
		status, code = StatusFailed, failCode(err, FailClaude)
		if _, ok := errors.AsType[failure](err); !ok {
			/* Not from a server's answer: storage or the database. */
			slog.ErrorContext(ctx, "[ExtractService] 뽑는 중 오류", "id", id, "error", err)
		}
		err = s.fail(ctx, x, started, code, out.transcript)
	} else {
		err = s.finish(ctx, x, started, out)
	}
	if err != nil {
		slog.ErrorContext(ctx, "[ExtractService] 뽑기 결과를 저장하지 못함", "id", id, "error", err)
		return
	}
	slog.InfoContext(ctx, "[ExtractService] 뽑기 끝", "id", id, "kind", x.Kind, "status", status, "failCode", code,
		"durationMs", time.Since(began).Milliseconds(), "items", len(out.items), "dropped", out.dropped,
		"inputTokens", out.inputTokens, "outputTokens", out.outputTokens, "attempt", x.Attempts)
}

/* begin marks the start of a try, and only then takes it off the queue: from here on its start time says whether it is alive. */
func (s *Service) begin(ctx context.Context, id string, started time.Time) (extraction, error) {
	defer s.queued.Delete(id)
	rows, err := s.pool.Query(ctx, `UPDATE pl_event_extractions SET started_dt = $2 WHERE id = $1 AND status = 'PENDING' RETURNING `+extractionColumns, id, started)
	if err != nil {
		return extraction{}, err
	}
	return pgx.CollectExactlyOneRow(rows, scanExtraction)
}

/* tried is extract, with a panic turned into a failure like any other. */
func (s *Service) tried(ctx context.Context, x extraction) (out outcome, err error) {
	defer func() {
		if p := recover(); p != nil {
			logPanic(ctx, x.ID, p)
			err = failure(FailClaude)
		}
	}()
	return s.extract(ctx, x)
}

/* kept reports whether the extraction is still there and not discarded. */
func (s *Service) kept(ctx context.Context, id string) (bool, error) {
	return platform.Exists(ctx, s.pool, `SELECT 1 FROM pl_event_extractions WHERE id = $1 AND discard_dt IS NULL`, id)
}

/* extract does the calls of one try. What it returns with an error is what was reached before it. */
func (s *Service) extract(ctx context.Context, x extraction) (outcome, error) {
	var out outcome
	if s.claude == nil {
		return out, failure(FailClaude)
	}
	data, err := s.store.Get(ctx, sourceKey(x.UserID, x.ID))
	if errors.Is(err, objectstore.ErrNotFound) {
		return out, failure(FailSource)
	}
	if err != nil {
		return out, err
	}
	var jpeg []byte
	text := ""
	switch x.Kind {
	case KindImage:
		jpeg = data
	case KindText:
		text = string(data)
	case KindAudio:
		if s.stt == nil {
			return out, failure(FailSTT)
		}
		heard, length, err := s.stt.transcribe(ctx, s.sttLimit, data, platform.Deref(x.ContentType))
		if err != nil {
			return out, err
		}
		if length > MaxAudio {
			return out, failure(FailAudioLong)
		}
		out.transcript, text = &heard, heard
		if heard == "" {
			/* Nothing was said: no candidates, and nothing to ask the model. */
			return out, nil
		}
	}
	calendars, err := calendarsOf(ctx, s.pool, x.UserID)
	if err != nil {
		return out, err
	}
	/* Transcribing takes a while: what was discarded meanwhile is not sent on. */
	if ok, err := s.kept(ctx, x.ID); err != nil {
		return out, err
	} else if !ok {
		return out, failure(FailSource)
	}
	now := s.now()
	a, err := s.claude.ask(ctx, s.claudeLimit, systemPrompt, jpeg, userText(x.Kind, now, calendars, text))
	out.inputTokens, out.outputTokens = a.InputTokens, a.OutputTokens
	if err != nil {
		return out, err
	}
	out.items, out.dropped, err = check(a.Text, now, calendars)
	return out, err
}

/* calendarsOf lists the user's calendars in the order they joined them, the order of the numbers the model sees. */
func calendarsOf(ctx context.Context, db platform.DB, userID string) ([]named, error) {
	rows, err := db.Query(ctx, `SELECT c.id, c.calendar_name FROM pl_calendar_members m JOIN pl_calendars c ON c.id = m.calendar_id
		WHERE m.user_id = $1 AND c.use_yn = 'Y' ORDER BY m.create_dt, m.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (named, error) {
		var n named
		err := r.Scan(&n.ID, &n.Name)
		return n, err
	})
}

/* mine locks the row when it is still this try's: PENDING with the start time the try wrote. */
func mine(ctx context.Context, tx platform.DB, id string, started time.Time) (extraction, bool, error) {
	rows, err := tx.Query(ctx, `SELECT `+extractionColumns+` FROM pl_event_extractions WHERE id = $1 AND status = 'PENDING' AND started_dt = $2 FOR UPDATE`, id, started)
	if err != nil {
		return extraction{}, false, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanExtraction)
	if errors.Is(err, pgx.ErrNoRows) {
		return extraction{}, false, nil
	}
	return x, err == nil, err
}

/*
finish stores the candidates and READY. Candidates of an earlier try are not kept: a try starts
from a failed extraction, which has none. An extraction with no candidate, or discarded while it
was worked on, needs neither its source nor its text any longer.
*/
func (s *Service) finish(ctx context.Context, x extraction, started time.Time, out outcome) error {
	gone := false
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		now, ok, err := mine(ctx, tx, x.ID, started)
		if err != nil || !ok {
			return err
		}
		items := out.items
		if now.DiscardDt != nil {
			items = nil
		}
		at := platform.Now()
		for i, c := range items {
			if _, err := tx.Exec(ctx, `INSERT INTO pl_event_extraction_items (id, extraction_id, seq, status, title, memo, start_dt, end_dt, all_day_yn,
				calendar_id, color, unsure_fields, source_line, creator, create_dt, modifier, modify_dt)
				VALUES ($1, $2, $3, 'OPEN', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $13, $14)`,
				platform.NewID(), x.ID, i+1, c.Title, c.Memo, c.Start, c.End, yn(c.AllDay), c.CalendarID, c.Color, joinUnsure(c.Unsure), c.Source,
				platform.SystemAuditor, at); err != nil {
				return err
			}
		}
		gone = len(items) == 0
		_, err = tx.Exec(ctx, `UPDATE pl_event_extractions SET status = 'READY', fail_code = NULL,
			transcript = CASE WHEN $3 = 'Y' THEN COALESCE($2, transcript) END, source_yn = $3, modifier = $4, modify_dt = $5 WHERE id = $1`, x.ID, out.transcript, yn(!gone), platform.SystemAuditor, at)
		return err
	})
	if err == nil && gone {
		s.removeSource(ctx, x.UserID, x.ID)
	}
	return err
}

/* fail stores FAILED with its code, and the transcript when the try got that far. A discarded one keeps neither text nor source. */
func (s *Service) fail(ctx context.Context, x extraction, started time.Time, code string, transcript *string) error {
	gone := false
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		now, ok, err := mine(ctx, tx, x.ID, started)
		if err != nil || !ok {
			return err
		}
		gone = now.DiscardDt != nil
		_, err = tx.Exec(ctx, `UPDATE pl_event_extractions SET status = 'FAILED', fail_code = $2,
			transcript = CASE WHEN $4 = 'Y' THEN COALESCE($3, transcript) END, source_yn = $4, modifier = $5, modify_dt = $6 WHERE id = $1`, x.ID, code, transcript, yn(!gone), platform.SystemAuditor, platform.Now())
		return err
	})
	if err == nil && gone {
		s.removeSource(ctx, x.UserID, x.ID)
	}
	return err
}

// FailStale marks extractions whose try began longer ago than any try takes (staleAfter) as FAILED
// (INTERRUPTED): the server that worked on them stopped. Those that wait here for their turn have
// not begun and are left alone. Nothing is tried again by itself.
func (s *Service) FailStale(ctx context.Context) (int64, error) {
	queued := []string{}
	s.queued.Range(func(id, _ any) bool {
		queued = append(queued, id.(string))
		return true
	})
	now := platform.Now()
	return platform.Affected(ctx, s.pool, `UPDATE pl_event_extractions SET status = 'FAILED', fail_code = $1, modifier = $2, modify_dt = $3
		WHERE status = 'PENDING' AND started_dt < $4 AND id <> ALL($5)`, FailInterrupted, platform.SystemAuditor, now, now.Add(-staleAfter), queued)
}

/* purgeBatch is how many extractions one round of Purge deletes. */
const purgeBatch = 200

// Purge deletes the extractions made more than KeepDays ago, with their candidates and stored
// sources. Events made from them stay. It locks the candidates as Discard does.
func (s *Service) Purge(ctx context.Context) (int, error) {
	before := platform.Now().AddDate(0, 0, -KeepDays)
	total := 0
	for {
		type old struct{ id, userID string }
		var batch []old
		err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
			batch = nil
			rows, err := tx.Query(ctx, `SELECT id, user_id FROM pl_event_extractions WHERE create_dt < $1 ORDER BY create_dt LIMIT $2 FOR UPDATE SKIP LOCKED`, before, purgeBatch)
			if err != nil {
				return err
			}
			if batch, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (old, error) {
				var o old
				err := r.Scan(&o.id, &o.userID)
				return o, err
			}); err != nil || len(batch) == 0 {
				return err
			}
			ids := make([]string, len(batch))
			for i, o := range batch {
				ids[i] = o.id
			}
			if _, err := calendar.LockCandidates(ctx, tx, `extraction_id = ANY($1)`, ids); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM pl_event_extraction_items WHERE extraction_id = ANY($1)`, ids); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM pl_event_extractions WHERE id = ANY($1)`, ids)
			return err
		})
		if err != nil {
			return total, err
		}
		for _, o := range batch {
			s.removeSource(ctx, o.userID, o.id)
		}
		total += len(batch)
		if len(batch) < purgeBatch {
			return total, nil
		}
	}
}

/* How many stored files one search for orphans reads, and how old an upload must be to count as one. */
const (
	orphanBatch = 1000
	orphanAge   = 24 * time.Hour
)

/*
uploadOf reads the user and extraction out of the key of a stored source. ok is false for any key
of another shape, and for an extraction made at or after before: its id carries when it was made.
*/
func uploadOf(key string, before time.Time) (userID, id string, ok bool) {
	rest, inside := strings.CutPrefix(key, allSources)
	parts := strings.Split(rest, "/")
	if !inside || len(parts) != 3 || parts[0] == "" || parts[2] == "" || parts[1] != strings.ToLower(parts[1]) {
		return "", "", false
	}
	made, err := ulid.ParseStrict(parts[1])
	if err != nil || !ulid.Time(made.Time()).Before(before) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// PurgeOrphans deletes stored sources that no extraction has: the server stopped after it wrote the
// file and before it wrote the row, or after a row went and before its file did. Only uploads more
// than a day old are looked at. The row is written in the request that stored the file, so none can
// still appear for those. One call reads at most orphanBatch files and the next goes on from there.
// Errors and logs carry no key.
func (s *Service) PurgeOrphans(ctx context.Context) (int, error) {
	keys, err := s.store.List(ctx, allSources, s.orphansAfter, orphanBatch)
	if err != nil {
		return 0, fmt.Errorf("list stored sources: %T", err)
	}
	before := time.Now().Add(-orphanAge)
	owners := map[string]string{}
	var ids []string
	for _, key := range keys {
		if userID, id, ok := uploadOf(key, before); ok && owners[id] == "" {
			owners[id] = userID
			ids = append(ids, id)
		}
	}
	var known []string
	if len(ids) > 0 {
		if known, err = platform.Strings(s.pool.Query(ctx, `SELECT id FROM pl_event_extractions WHERE id = ANY($1)`, ids)); err != nil {
			return 0, err
		}
	}
	s.orphansAfter = ""
	if len(keys) == orphanBatch {
		s.orphansAfter = keys[len(keys)-1]
	}
	removed, failed := 0, 0
	for _, id := range ids {
		if slices.Contains(known, id) {
			continue
		}
		if err := s.store.DeletePrefix(ctx, sourceFolder(owners[id], id)); err != nil {
			failed++
			continue
		}
		removed++
	}
	if failed > 0 {
		return removed, fmt.Errorf("%d stored sources not deleted", failed)
	}
	return removed, nil
}

/* How often Run looks for abandoned extractions, and how often it deletes old ones. */
const (
	sweepEvery = time.Minute
	purgeEvery = 24 * time.Hour
)

// Run fails abandoned extractions when the server starts and every minute after, and deletes
// old ones and orphaned sources when it starts and once a day. It returns when ctx ends.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	var purged time.Time
	for {
		if n, err := s.FailStale(ctx); err != nil {
			slog.ErrorContext(ctx, "[ExtractService] 멈춘 뽑기 정리 실패", "error", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "[ExtractService] 멈춘 뽑기를 실패로 바꿈", "count", n)
		}
		if time.Since(purged) >= purgeEvery {
			purged = time.Now()
			if n, err := s.Purge(ctx); err != nil {
				slog.ErrorContext(ctx, "[ExtractService] 오래된 뽑기 삭제 실패", "error", err)
			} else if n > 0 {
				slog.InfoContext(ctx, "[ExtractService] 오래된 뽑기 삭제", "count", n, "days", KeepDays)
			}
			n, err := s.PurgeOrphans(ctx)
			if err != nil {
				slog.ErrorContext(ctx, "[ExtractService] 줄 없는 원본 삭제 실패", "error", err)
			}
			if n > 0 {
				slog.InfoContext(ctx, "[ExtractService] 줄 없는 원본 삭제", "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
