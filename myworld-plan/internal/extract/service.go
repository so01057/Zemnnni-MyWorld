// Package extract reads event candidates out of a photo, a voice memo or text. An allowed user
// uploads one of the three; that makes an extraction, which is worked on in the background (a
// voice memo is first transcribed inside the cluster, then the Claude API is asked once) and ends
// with zero or more candidates. A candidate is no event: it is in no calendar, sends no
// notification and only its owner sees it, until the owner saves it. Then it becomes an event
// through the same rules as any new event.
//
// What is no longer needed goes at once. A discarded candidate keeps none of its fields and a saved
// one only its title and event. When no candidate is open any more, the stored source (the photo
// redrawn without its metadata, the audio, the text) and the transcript go. A discarded extraction
// keeps only the row the day's limit counts. Everything left goes after 30 days.
//
// Logs carry the extraction id, kind, status, duration and token counts. They never carry a file
// name, the transcript, a title, a memo, the model's answer or a key.
package extract

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/event"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/notification"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// What was uploaded.
const (
	KindImage = "image"
	KindAudio = "audio"
	KindText  = "text"
)

// Where an extraction is.
const (
	StatusPending = "PENDING"
	StatusReady   = "READY"
	StatusFailed  = "FAILED"
)

// Where a candidate is.
const (
	ItemOpen      = "OPEN"
	ItemSaved     = "SAVED"
	ItemDiscarded = "DISCARDED"
)

// Limits.
const (
	// MaxText is how many characters typed text may have.
	MaxText = 4000
	// DefaultDailyLimit is how many runs (first tries and retries) one user has in a day of Korea.
	DefaultDailyLimit = 30
	// MaxAttempts is how often one extraction is tried, the first try included.
	MaxAttempts = 3
	// Running is how many extractions the service works on at once.
	Running = 2
	// KeepDays is how long an extraction and its candidates are kept.
	KeepDays = 30
	// ImageSide is the longest side of the photo sent to the model, the size it reads without scaling down.
	ImageSide    = 1568
	imageQuality = 85
	/* How long one call may take. */
	claudeLimit = 90 * time.Second
	sttLimit    = 120 * time.Second
	/* After how long a try that has not ended counts as abandoned: the longest one, and some room. */
	staleAfter = sttLimit + claudeLimit + 30*time.Second
)

// Settings turn the feature on. Without APIKey nobody has it; without STTURL voice memos are off.
// The last three are for tests: zero means the real clock and the real limits.
type Settings struct {
	UserIDs     []string
	APIKey      string
	BaseURL     string
	Model       string
	STTURL      string
	DailyLimit  int
	Now         func() time.Time
	ClaudeLimit time.Duration
	STTLimit    time.Duration
}

// Service holds the extractions.
type Service struct {
	pool        *pgxpool.Pool
	store       objectstore.Store
	events      *event.Service
	claude      *claude
	stt         *stt
	allowed     map[string]bool
	dailyLimit  int
	now         func() time.Time
	claudeLimit time.Duration
	sttLimit    time.Duration
	slots       chan struct{}
	jobs        sync.WaitGroup
	/* queued has the id of each extraction that waits here for a slot, which FailStale leaves alone. */
	queued sync.Map
	/* orphansAfter is the last key the search for orphans read, "" to begin again; only PurgeOrphans uses it. */
	orphansAfter string
}

func NewService(pool *pgxpool.Pool, store objectstore.Store, events *event.Service, set Settings) *Service {
	s := &Service{pool: pool, store: store, events: events, allowed: map[string]bool{}, dailyLimit: set.DailyLimit,
		now: set.Now, claudeLimit: set.ClaudeLimit, sttLimit: set.STTLimit, slots: make(chan struct{}, Running)}
	for _, id := range set.UserIDs {
		s.allowed[id] = true
	}
	if set.APIKey != "" {
		s.claude = newClaude(set.BaseURL, set.APIKey, set.Model)
	}
	if set.STTURL != "" {
		s.stt = newSTT(set.STTURL)
	}
	if s.dailyLimit <= 0 {
		s.dailyLimit = DefaultDailyLimit
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.claudeLimit <= 0 {
		s.claudeLimit = claudeLimit
	}
	if s.sttLimit <= 0 {
		s.sttLimit = sttLimit
	}
	return s
}

// Access is what a user may send.
type Access struct {
	Enabled bool `json:"enabled"`
	Image   bool `json:"image"`
	Audio   bool `json:"audio"`
	Text    bool `json:"text"`
}

// Access tells what userID may send: nothing unless they are on the list and the key is set,
// voice memos only with the transcription service.
func (s *Service) Access(userID string) Access {
	on := s.allowed[userID] && s.claude != nil
	return Access{Enabled: on, Image: on, Audio: on && s.stt != nil, Text: on}
}

// Wait returns when no extraction is being worked on any more.
func (s *Service) Wait() { s.jobs.Wait() }

/* extraction is one pl_event_extractions row. */
type extraction struct {
	ID          string
	UserID      string
	Kind        string
	Status      string
	FailCode    *string
	Transcript  *string
	ContentType *string
	SourceYn    string
	Attempts    int
	StartedDt   time.Time
	DiscardDt   *time.Time
	CreateDt    time.Time
}

const extractionColumns = `id, user_id, kind, status, fail_code, transcript, content_type, source_yn, attempt_count, started_dt, discard_dt, create_dt`

func scanExtraction(r pgx.CollectableRow) (extraction, error) {
	var x extraction
	err := r.Scan(&x.ID, &x.UserID, &x.Kind, &x.Status, &x.FailCode, &x.Transcript, &x.ContentType, &x.SourceYn, &x.Attempts,
		&x.StartedDt, &x.DiscardDt, &x.CreateDt)
	return x, err
}

/* item is one pl_event_extraction_items row. Only an open one has every field; see closeItem. */
type item struct {
	ID           string
	ExtractionID string
	Status       string
	Candidate
	EventID *string
}

const itemColumns = `id, extraction_id, status, title, memo, start_dt, end_dt, all_day_yn, calendar_id, color, unsure_fields, source_line, event_id`

func scanItem(r pgx.CollectableRow) (item, error) {
	var x item
	var title, allDay *string
	var start, end *time.Time
	var unsure string
	if err := r.Scan(&x.ID, &x.ExtractionID, &x.Status, &title, &x.Memo, &start, &end, &allDay, &x.CalendarID, &x.Color,
		&unsure, &x.Source, &x.EventID); err != nil {
		return x, err
	}
	x.Title, x.AllDay, x.Unsure = platform.Deref(title), platform.Deref(allDay) == "Y", splitUnsure(unsure)
	if start != nil && end != nil {
		x.Start, x.End = *start, *end
	}
	return x, nil
}

// ItemResponse is one candidate. A saved one has only its title and eventId, a discarded one no
// field at all: the rest is nil, as it is in the table.
type ItemResponse struct {
	ID           string          `json:"id"`
	Status       string          `json:"status"`
	Title        *string         `json:"title"`
	Memo         *string         `json:"memo"`
	StartDt      *jtime.DateTime `json:"startDt"`
	EndDt        *jtime.DateTime `json:"endDt"`
	AllDayYn     *string         `json:"allDayYn"`
	CalendarID   *string         `json:"calendarId"`
	Color        *string         `json:"color"`
	UnsureFields []string        `json:"unsureFields"`
	SourceLine   *string         `json:"sourceLine"`
	EventID      *string         `json:"eventId"`
}

// Response is one extraction with its candidates. Transcript is what was heard or typed, nil for
// a photo and once no candidate is open any more. RetryYn says whether a failed one can be tried again.
type Response struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Status     string         `json:"status"`
	FailCode   *string        `json:"failCode"`
	Transcript *string        `json:"transcript"`
	RetryYn    string         `json:"retryYn"`
	CreateDt   jtime.DateTime `json:"createDt"`
	Items      []ItemResponse `json:"items"`
}

func yn(v bool) string {
	if v {
		return "Y"
	}
	return "N"
}

func itemResponse(x item) ItemResponse {
	out := ItemResponse{ID: x.ID, Status: x.Status, Memo: x.Memo, CalendarID: x.CalendarID, Color: x.Color,
		UnsureFields: platform.NonNil(x.Unsure), SourceLine: x.Source, EventID: x.EventID}
	if x.Status != ItemDiscarded {
		out.Title = &x.Title
	}
	if x.Status == ItemOpen {
		start, end := jtime.DateTime(x.Start), jtime.DateTime(x.End)
		out.StartDt, out.EndDt, out.AllDayYn = &start, &end, platform.Ptr(yn(x.AllDay))
	}
	return out
}

func (x extraction) retryable() bool {
	return x.Status == StatusFailed && x.SourceYn == "Y" && x.Attempts < MaxAttempts
}

func responseOf(x extraction, items []item) Response {
	out := Response{ID: x.ID, Kind: x.Kind, Status: x.Status, FailCode: x.FailCode, Transcript: x.Transcript, RetryYn: yn(x.retryable()),
		CreateDt: jtime.DateTime(x.CreateDt), Items: []ItemResponse{}}
	for _, i := range items {
		out.Items = append(out.Items, itemResponse(i))
	}
	return out
}

/* allSources is the folder of every stored source, and of nothing else. */
const allSources = "plan/extractions/"

/* sourceFolder holds what one extraction keeps in storage; userFolder holds every extraction of a user. */
func userFolder(userID string) string       { return allSources + userID + "/" }
func sourceFolder(userID, id string) string { return userFolder(userID) + id + "/" }
func sourceKey(userID, id string) string    { return sourceFolder(userID, id) + "source" }

/* owned reads the user's extraction that is not discarded: PLAN059 for one that is missing or somebody else's. */
func owned(ctx context.Context, db platform.DB, id, userID string, lock bool) (extraction, error) {
	q := `SELECT ` + extractionColumns + ` FROM pl_event_extractions WHERE id = $1 AND user_id = $2 AND discard_dt IS NULL`
	if lock {
		q += ` FOR UPDATE`
	}
	rows, err := db.Query(ctx, q, id, userID)
	if err != nil {
		return extraction{}, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanExtraction)
	if errors.Is(err, pgx.ErrNoRows) {
		return extraction{}, planerr.New(planerr.ExtractNotFound)
	}
	return x, err
}

func itemsOf(ctx context.Context, db platform.DB, ids []string) (map[string][]item, error) {
	out := map[string][]item{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT `+itemColumns+` FROM pl_event_extraction_items WHERE extraction_id = ANY($1) ORDER BY seq, id`, ids)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, scanItem)
	for _, i := range items {
		out[i.ExtractionID] = append(out[i.ExtractionID], i)
	}
	return out, err
}

func oneItem(ctx context.Context, db platform.DB, extractionID, itemID string) (item, error) {
	rows, err := db.Query(ctx, `SELECT `+itemColumns+` FROM pl_event_extraction_items WHERE id = $1 AND extraction_id = $2`, itemID, extractionID)
	if err != nil {
		return item{}, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanItem)
	if errors.Is(err, pgx.ErrNoRows) {
		return item{}, planerr.New(planerr.ExtractItemNotFound)
	}
	return x, err
}

func (s *Service) read(ctx context.Context, db platform.DB, x extraction) (Response, error) {
	items, err := itemsOf(ctx, db, []string{x.ID})
	if err != nil {
		return Response{}, err
	}
	return responseOf(x, items[x.ID]), nil
}

// List is the user's extractions that still need them, newest first: being worked on, failed, or
// with a candidate that is neither saved nor discarded.
func (s *Service) List(ctx context.Context, userID string) ([]Response, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+extractionColumns+` FROM pl_event_extractions x
		WHERE x.user_id = $1 AND x.discard_dt IS NULL AND (x.status IN ('PENDING', 'FAILED')
			OR EXISTS (SELECT 1 FROM pl_event_extraction_items i WHERE i.extraction_id = x.id AND i.status = 'OPEN'))
		ORDER BY x.create_dt DESC, x.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, scanExtraction)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(found))
	for i, x := range found {
		ids[i] = x.ID
	}
	items, err := itemsOf(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	out := []Response{}
	for _, x := range found {
		out = append(out, responseOf(x, items[x.ID]))
	}
	return out, nil
}

// Get is one extraction of the user.
func (s *Service) Get(ctx context.Context, id, userID string) (Response, error) {
	x, err := owned(ctx, s.pool, id, userID, false)
	if err != nil {
		return Response{}, err
	}
	return s.read(ctx, s.pool, x)
}

/* byUploadKey finds the extraction the user made with this upload key, discarded or not. */
func byUploadKey(ctx context.Context, db platform.DB, userID string, key *string) (*extraction, error) {
	if key == nil {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+extractionColumns+` FROM pl_event_extractions WHERE user_id = $1 AND upload_key = $2`, userID, *key)
	if err != nil {
		return nil, err
	}
	x, err := pgx.CollectExactlyOneRow(rows, scanExtraction)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &x, err
}

/* lockUser makes the user's uploads and retries take turns, so the daily limit and "one at a time" are counted on settled rows. */
func lockUser(ctx context.Context, tx platform.DB, userID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "pl_event_extractions:"+userID)
	return err
}

// LockUser takes every lock of userID's extractions, inside the caller's transaction and before it
// locks a calendar: the order saving a candidate keeps (extraction, calendar, candidate).
func (s *Service) LockUser(ctx context.Context, tx platform.DB, userID string) error {
	if err := lockUser(ctx, tx, userID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT id FROM pl_event_extractions WHERE user_id = $1 ORDER BY id FOR UPDATE`, userID)
	return err
}

/* day returns the start and end, as stored audit times (UTC), of the day in Korea that now falls in. */
func day(now time.Time) (time.Time, time.Time) {
	k := now.In(seoul)
	start := time.Date(k.Year(), k.Month(), k.Day(), 0, 0, 0, 0, seoul).UTC()
	return start, start.AddDate(0, 0, 1)
}

/* errStored ends the transaction of an upload whose key turned out to be stored already. */
var errStored = errors.New("extraction already stored")

/*
source checks what was uploaded and returns what is kept and sent on. A photo meets the day
photos' type and size rules and is redrawn as a JPEG of at most ImageSide, which leaves its
metadata (the place it was taken included) behind; the upload itself is not kept. A voice memo
is kept as it came. Text is trimmed.
*/
func (s *Service) source(ctx context.Context, kind string, data []byte, text string) (body []byte, contentType string, transcript *string, err error) {
	switch kind {
	case KindImage:
		if data == nil {
			return nil, "", nil, planerr.New(planerr.ExtractFileRequired)
		}
		body, err = dayphoto.Redrawn(ctx, data, ImageSide, imageQuality)
		return body, "image/jpeg", nil, err
	case KindAudio:
		if s.stt == nil {
			return nil, "", nil, planerr.New(planerr.ExtractAudioUnavailable)
		}
		contentType, err = checkAudio(data)
		return data, contentType, nil, err
	case KindText:
		text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
		if text == "" || utf8.RuneCountInString(text) > MaxText {
			return nil, "", nil, planerr.New(planerr.ExtractTextInvalid, MaxText)
		}
		return []byte(text), "text/plain; charset=utf-8", &text, nil
	}
	return nil, "", nil, response.ErrInvalidRequest
}

/*
admit decides, under the user's lock, what an upload may become. It returns the extraction the
upload key already names (PLAN059 when that one was discarded), and refuses a new one like
requireTurn. nil and no error is a new extraction.
*/
func (s *Service) admit(ctx context.Context, tx platform.DB, userID string, uploadKey *string) (*extraction, error) {
	if err := lockUser(ctx, tx, userID); err != nil {
		return nil, err
	}
	stored, err := byUploadKey(ctx, tx, userID, uploadKey)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, s.requireTurn(ctx, tx, userID)
	}
	if stored.DiscardDt != nil {
		return nil, planerr.New(planerr.ExtractNotFound)
	}
	return stored, nil
}

/*
requireTurn refuses a run past the day's limit (PLAN058) and one while the user has another being
worked on (PLAN057). Each run counts on its own day, first tries and retries alike, since each may
ask the model once.
*/
func (s *Service) requireTurn(ctx context.Context, tx platform.DB, userID string) error {
	from, to := day(s.now())
	runs, err := platform.Count(ctx, tx, `SELECT count(*) FROM pl_event_extractions x CROSS JOIN LATERAL unnest(x.run_dts) AS r (run_dt)
		WHERE x.user_id = $1 AND r.run_dt >= $2 AND r.run_dt < $3`, userID, from, to)
	if err != nil {
		return err
	}
	if runs >= int64(s.dailyLimit) {
		return planerr.New(planerr.ExtractDailyLimit, s.dailyLimit)
	}
	return requireIdle(ctx, tx, userID)
}

// Create stores an upload as a new extraction and starts working on it. created is false when the
// upload key names one the user already made, which is returned as it is now. What admit refuses is
// refused before the upload is looked at or stored, and asked once more in the transaction that
// writes the row, for uploads that came at the same time.
func (s *Service) Create(ctx context.Context, userID, kind string, data []byte, text string, uploadKey *string) (out Response, created bool, err error) {
	var stored *extraction
	if err := platform.InTx(ctx, s.pool, func(tx platform.DB) (err error) {
		stored, err = s.admit(ctx, tx, userID, uploadKey)
		return err
	}); err != nil {
		return Response{}, false, err
	}
	if stored != nil {
		out, err = s.read(ctx, s.pool, *stored)
		return out, false, err
	}
	body, contentType, transcript, err := s.source(ctx, kind, data, text)
	if err != nil {
		return Response{}, false, err
	}
	now := platform.Now()
	x := extraction{ID: platform.NewID(), UserID: userID, Kind: kind, Status: StatusPending, Transcript: transcript,
		ContentType: &contentType, SourceYn: "Y", Attempts: 1, StartedDt: now, CreateDt: now}
	if err := s.store.Put(ctx, sourceKey(userID, x.ID), contentType, body); err != nil {
		return Response{}, false, err
	}
	recorded := false
	err = platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if stored, err = s.admit(ctx, tx, userID, uploadKey); err != nil {
			return err
		}
		if stored != nil {
			return errStored
		}
		_, err = tx.Exec(ctx, `INSERT INTO pl_event_extractions (id, user_id, kind, status, upload_key, transcript, content_type, byte_size,
			source_yn, attempt_count, run_dts, started_dt, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, 'PENDING', $4, $5, $6, $7, 'Y', 1, ARRAY[$8::timestamp], $8, $2, $8, $2, $8)`,
			x.ID, userID, kind, uploadKey, transcript, contentType, len(body), now)
		recorded = err == nil
		return err
	})
	if err != nil && !recorded {
		s.removeSource(ctx, userID, x.ID)
	}
	if errors.Is(err, errStored) {
		out, err = s.read(ctx, s.pool, *stored)
		return out, false, err
	}
	if err != nil {
		return Response{}, false, err
	}
	slog.InfoContext(ctx, "[ExtractService] 뽑기 접수", "id", x.ID, "kind", kind, "status", StatusPending, "bytes", len(body))
	s.start(ctx, x.ID)
	return responseOf(x, nil), true, nil
}

/* requireIdle refuses with PLAN057 while the user has an extraction being worked on. */
func requireIdle(ctx context.Context, tx platform.DB, userID string) error {
	busy, err := platform.Exists(ctx, tx, `SELECT 1 FROM pl_event_extractions WHERE user_id = $1 AND status = 'PENDING'`, userID)
	if err == nil && busy {
		return planerr.New(planerr.ExtractBusy)
	}
	return err
}

/* removeSource deletes what an extraction keeps in storage. A failure is logged and leaves an unreachable file. */
func (s *Service) removeSource(ctx context.Context, userID, id string) {
	if err := s.store.DeletePrefix(context.WithoutCancel(ctx), sourceFolder(userID, id)); err != nil {
		slog.ErrorContext(ctx, "[ExtractService] 원본 삭제 실패", "id", id, "error", err)
	}
}

// RemoveUser deletes every stored source of a withdrawn user, once their rows are committed away.
func (s *Service) RemoveUser(ctx context.Context, userID string) {
	if err := s.store.DeletePrefix(context.WithoutCancel(ctx), userFolder(userID)); err != nil {
		slog.ErrorContext(ctx, "[ExtractService] 탈퇴 회원의 원본 삭제 실패", "userId", userID, "error", err)
	}
}

// Retry works on a failed extraction again. Only one that failed, still has its source and has
// tries left can be retried (PLAN065), and a retry is a run like a first try (requireTurn).
func (s *Service) Retry(ctx context.Context, id, userID string) (Response, error) {
	var out Response
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		x, err := owned(ctx, tx, id, userID, true)
		if err != nil {
			return err
		}
		if !x.retryable() || (x.Kind == KindAudio && s.stt == nil) {
			return planerr.New(planerr.ExtractNotRetryable)
		}
		if err := s.requireTurn(ctx, tx, userID); err != nil {
			return err
		}
		now := platform.Now()
		if _, err := tx.Exec(ctx, `UPDATE pl_event_extractions SET status = 'PENDING', fail_code = NULL, attempt_count = attempt_count + 1,
			run_dts = array_append(run_dts, $2::timestamp), started_dt = $2, modifier = $3, modify_dt = $2 WHERE id = $1`, id, now, userID); err != nil {
			return err
		}
		x.Status, x.FailCode, x.Attempts, x.StartedDt = StatusPending, nil, x.Attempts+1, now
		out, err = s.read(ctx, tx, x)
		return err
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[ExtractService] 뽑기 다시 시도", "id", id, "kind", out.Kind, "status", StatusPending)
	s.start(ctx, id)
	return out, nil
}

// Patch is the fields of a candidate a person changes: only the ones sent. A field set here is no
// longer unsure.
type Patch struct {
	Title      *string
	Memo       **string
	StartDt    *time.Time
	EndDt      *time.Time
	AllDayYn   *string
	CalendarID **string
	Color      **string
}

func (p Patch) empty() bool {
	return p.Title == nil && p.Memo == nil && p.StartDt == nil && p.EndDt == nil && p.AllDayYn == nil && p.CalendarID == nil && p.Color == nil
}

/*
apply returns c with the patch on it, held to the rules of check: PLAN069 names the field that
breaks one, PLAN015 is an end before the start.
*/
func (p Patch) apply(c Candidate) (Candidate, error) {
	sure := map[string]bool{}
	bad := func(field string) (Candidate, error) {
		return Candidate{}, planerr.New(planerr.ExtractItemInvalid, field)
	}
	if p.Title != nil {
		title, ok := cleanTitle(*p.Title)
		if !ok {
			return bad(FieldTitle)
		}
		c.Title, sure[FieldTitle] = title, true
	}
	if p.Memo != nil {
		memo, ok := cleanMemo(*p.Memo)
		if !ok {
			return bad(FieldMemo)
		}
		c.Memo, sure[FieldMemo] = memo, true
	}
	if p.Color != nil {
		color, ok := cleanColor(*p.Color)
		if !ok {
			return bad(FieldColor)
		}
		c.Color = color
	}
	if p.AllDayYn != nil {
		if *p.AllDayYn != "Y" && *p.AllDayYn != "N" {
			return bad(FieldAllDay)
		}
		c.AllDay, sure[FieldAllDay] = *p.AllDayYn == "Y", true
	}
	if p.StartDt != nil {
		if p.StartDt.Year() < minYear || p.StartDt.Year() > maxYear {
			return bad(FieldStart)
		}
		c.Start, sure[FieldStart] = *p.StartDt, true
	}
	if p.EndDt != nil {
		if p.EndDt.Year() < minYear || p.EndDt.Year() > maxYear {
			return bad(FieldEnd)
		}
		c.End, sure[FieldEnd] = *p.EndDt, true
	}
	if c.End.Before(c.Start) {
		return Candidate{}, planerr.New(planerr.EventEndBeforeStart)
	}
	if p.CalendarID != nil {
		c.CalendarID, sure[FieldCalendar] = *p.CalendarID, true
	}
	var unsure []string
	for _, f := range c.Unsure {
		if !sure[f] {
			unsure = append(unsure, f)
		}
	}
	c.Unsure = unsure
	return c, nil
}

/*
writeItem stores the fields of an open candidate and returns the calendar it is in then. The calendar
is written only when the person set it (setCalendar), and then it is held (holdCalendar): x was read
without locking the row, so a calendar nobody set may have been cleared since.
*/
func writeItem(ctx context.Context, tx platform.DB, x item, setCalendar bool, userID string) (*string, error) {
	var calendarID *string
	err := tx.QueryRow(ctx, `UPDATE pl_event_extraction_items SET title = $2, memo = $3, start_dt = $4, end_dt = $5, all_day_yn = $6,
		calendar_id = CASE WHEN $7 THEN $8 ELSE calendar_id END, color = $9, unsure_fields = $10, modifier = $11, modify_dt = $12
		WHERE id = $1 RETURNING calendar_id`,
		x.ID, x.Title, x.Memo, x.Start, x.End, yn(x.AllDay), setCalendar, x.CalendarID, x.Color, joinUnsure(x.Unsure), userID, platform.Now()).Scan(&calendarID)
	return calendarID, err
}

/*
closeItem makes an open candidate SAVED or DISCARDED and clears what it said. A saved one keeps the
title and event the "saved" card shows; a discarded one is given neither.
*/
func closeItem(ctx context.Context, tx platform.DB, itemID, status string, title, eventID *string, userID string) error {
	_, err := tx.Exec(ctx, `UPDATE pl_event_extraction_items SET status = $2, title = $3, event_id = $4, memo = NULL, start_dt = NULL, end_dt = NULL,
		all_day_yn = NULL, calendar_id = NULL, color = NULL, unsure_fields = '', source_line = NULL, modifier = $5, modify_dt = $6 WHERE id = $1`,
		itemID, status, title, eventID, userID, platform.Now())
	return err
}

/*
holdCalendar makes sure the candidate's calendar is one the user belongs to, and keeps it so
until the transaction ends. A calendar that is gone or not the user's is PLAN056, the same as
none: the person picks another. The calendar is held before the candidate is written, the order
calendar.Purge and leaving a calendar keep when they clear candidates.
*/
func holdCalendar(ctx context.Context, tx platform.DB, calendarID *string, userID string) error {
	if calendarID == nil || *calendarID == "" {
		return planerr.New(planerr.ExtractCalendarRequired)
	}
	err := calendar.HoldAsMember(ctx, tx, *calendarID, userID)
	if e, ok := errors.AsType[*response.Error](err); ok && (e.Code == string(planerr.CalendarAccessDenied) || e.Code == string(planerr.CalendarNotFound)) {
		return planerr.New(planerr.ExtractCalendarRequired)
	}
	return err
}

// PatchItem changes the sent fields of an open candidate.
func (s *Service) PatchItem(ctx context.Context, id, itemID, userID string, p Patch) (ItemResponse, error) {
	var out item
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if _, err := owned(ctx, tx, id, userID, true); err != nil {
			return err
		}
		x, err := oneItem(ctx, tx, id, itemID)
		if err != nil {
			return err
		}
		if x.Status != ItemOpen {
			return planerr.New(planerr.ExtractItemClosed)
		}
		if x.Candidate, err = p.apply(x.Candidate); err != nil {
			return err
		}
		if p.CalendarID != nil && *p.CalendarID != nil {
			if err := holdCalendar(ctx, tx, *p.CalendarID, userID); err != nil {
				return err
			}
		}
		x.CalendarID, err = writeItem(ctx, tx, x, p.CalendarID != nil, userID)
		out = x
		return err
	})
	return itemResponse(out), err
}

/* settle drops the text and marks the source as gone when the extraction has no open candidate left, and reports whether it did. */
func settle(ctx context.Context, tx platform.DB, id string) (bool, error) {
	n, err := platform.Affected(ctx, tx, `UPDATE pl_event_extractions x SET source_yn = 'N', transcript = NULL, modify_dt = $2
		WHERE x.id = $1 AND x.source_yn = 'Y' AND x.status = 'READY'
		AND NOT EXISTS (SELECT 1 FROM pl_event_extraction_items i WHERE i.extraction_id = x.id AND i.status = 'OPEN')`, id, platform.Now())
	return n > 0, err
}

// SaveItem makes an event of a candidate, after changing the sent fields. The event and the
// candidate's SAVED mark commit together, and the event is made by event.Service, so membership,
// the calendar lock, the value checks and the notification to the other members are those of any
// new event. Saving a saved candidate again returns the event it became. Without a calendar the
// user belongs to it is PLAN056.
func (s *Service) SaveItem(ctx context.Context, id, itemID, userID string, p Patch) (event.Response, error) {
	var out event.Response
	var pending notification.Pending
	var saved *string
	settled := false
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		pending = nil
		if _, err := owned(ctx, tx, id, userID, true); err != nil {
			return err
		}
		x, err := oneItem(ctx, tx, id, itemID)
		if err != nil {
			return err
		}
		switch x.Status {
		case ItemSaved:
			saved = x.EventID
			return nil
		case ItemDiscarded:
			return planerr.New(planerr.ExtractItemClosed)
		}
		if x.Candidate, err = p.apply(x.Candidate); err != nil {
			return err
		}
		if err := holdCalendar(ctx, tx, x.CalendarID, userID); err != nil {
			return err
		}
		start, end := jtime.DateTime(x.Start), jtime.DateTime(x.End)
		out, err = s.events.CreateIn(ctx, tx, event.CreateRequest{CalendarID: x.CalendarID, Title: &x.Title, Memo: x.Memo,
			StartDt: &start, EndDt: &end, AllDayYn: platform.Ptr(yn(x.AllDay)), Color: x.Color}, userID, &pending)
		if err != nil {
			return err
		}
		if err := closeItem(ctx, tx, itemID, ItemSaved, &x.Title, &out.ID, userID); err != nil {
			return err
		}
		settled, err = settle(ctx, tx, id)
		return err
	})
	if err != nil {
		return event.Response{}, err
	}
	if saved != nil {
		return s.events.Get(ctx, *saved, userID)
	}
	s.events.Flush(pending)
	if settled {
		s.removeSource(ctx, userID, id)
	}
	slog.InfoContext(ctx, "[ExtractService] 후보를 일정으로 저장", "id", id, "itemId", itemID, "eventId", out.ID)
	return out, nil
}

// DiscardItem drops a candidate. Dropping a dropped one changes nothing; a saved one is PLAN066.
func (s *Service) DiscardItem(ctx context.Context, id, itemID, userID string) error {
	settled := false
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if _, err := owned(ctx, tx, id, userID, true); err != nil {
			return err
		}
		x, err := oneItem(ctx, tx, id, itemID)
		if err != nil {
			return err
		}
		switch x.Status {
		case ItemSaved:
			return planerr.New(planerr.ExtractItemClosed)
		case ItemDiscarded:
			return nil
		}
		if err := closeItem(ctx, tx, itemID, ItemDiscarded, nil, nil, userID); err != nil {
			return err
		}
		settled, err = settle(ctx, tx, id)
		return err
	})
	if err == nil && settled {
		s.removeSource(ctx, userID, id)
	}
	return err
}

// Discard drops a whole extraction: its candidates, text and source are deleted at once, also while
// it is being worked on, and it is not listed or found any more. Events made from it stay. Its row
// stays, with nothing of the material, for the day's count and for its upload key.
//
// It locks the candidates the way a calendar that is deleted or left does (calendar.LockCandidates).
func (s *Service) Discard(ctx context.Context, id, userID string) error {
	err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
		if _, err := owned(ctx, tx, id, userID, true); err != nil {
			return err
		}
		if _, err := calendar.LockCandidates(ctx, tx, `extraction_id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM pl_event_extraction_items WHERE extraction_id = $1`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE pl_event_extractions SET discard_dt = $2, source_yn = 'N', transcript = NULL,
			modifier = $3, modify_dt = $2 WHERE id = $1`, id, platform.Now(), userID)
		return err
	})
	if err != nil {
		return err
	}
	s.removeSource(ctx, userID, id)
	slog.InfoContext(ctx, "[ExtractService] 뽑기 버림", "id", id)
	return nil
}
