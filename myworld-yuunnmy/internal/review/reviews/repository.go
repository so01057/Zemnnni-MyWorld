package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/llm"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/vision"
)

// highEditRatio is where a PIPELINE post counts as rewritten by the owner, good as an example.
const highEditRatio = 0.3

// Repository is the data layer: SQL in, plain rows out. Times are Korea's wall clock.
type Repository struct {
	pool *pgxpool.Pool
	/* notify: a draft that ends or fails also writes a notification to the outbox (Notifying). */
	notify bool
}

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

/* createTries bounds CreateReview when the review holding the key is deleted between its insert and its read. */
const createTries = 3

/*
CreateReview adds a review and returns its id. With a key the owner already made a review with, it
adds nothing and returns that review's id: an insert that meets one still being committed waits for
it, so of requests at the same time one adds and the others read what it added.
*/
func (r *Repository) CreateReview(ctx context.Context, x Review, key *string, actor string) (string, error) {
	points, menus, place, places, err := inputJSON(x)
	if err != nil {
		return "", err
	}
	at := now()
	for try := 1; try <= createTries; try++ {
		tag, err := r.pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, status, store_name, points, menus, place, location, concept_id,
				sponsored_yn, category, sponsor_code_html, extra_request, creator, create_dt, modifier, modify_dt, sponsor_template_id, sponsor_code_value,
				post_type, places, request_key)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $14, $15, $16, $17, $18, $19, $20)
			ON CONFLICT (owner_user_id, request_key) WHERE request_key IS NOT NULL DO NOTHING`,
			x.ReviewID, x.OwnerUserID, x.Status, x.StoreName, points, menus, place, x.Location, x.ConceptID, sponsoredYn(x.SponsorCode), x.Category,
			x.SponsorCode, x.ExtraRequest, actor, at, x.SponsorTemplateID, x.SponsorCodeValue, postTypeOf(x), places, key)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 1 {
			return x.ReviewID, nil
		}
		id, err := r.ReviewIDByKey(ctx, x.OwnerUserID, *key)
		if err != nil || id != "" {
			return id, err
		}
	}
	return "", errors.New("같은 요청 키의 리뷰가 만드는 도중 거듭 지워짐")
}

// ReviewIDByKey returns the id of the owner's review made with the request key, or empty.
func (r *Repository) ReviewIDByKey(ctx context.Context, owner, key string) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `SELECT review_id FROM yu_review WHERE owner_user_id = $1 AND request_key = $2`, owner, key).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

/* postTypeOf is the review's post type as its column keeps it: one made without a type is a store review. */
func postTypeOf(x Review) string {
	if x.PostType == "" {
		return blocks.PostReview
	}
	return x.PostType
}

/* inputJSON is the review's JSONB columns: points, menus, the place (nil, SQL NULL, when there is none) and the places. */
func inputJSON(x Review) (points, menus, place, places []byte, err error) {
	if points, err = json.Marshal(x.Points); err != nil {
		return nil, nil, nil, nil, err
	}
	m := x.Menus
	if m == nil {
		m = []blocks.Menu{}
	}
	if menus, err = json.Marshal(m); err != nil {
		return nil, nil, nil, nil, err
	}
	if x.Place != nil {
		if place, err = json.Marshal(x.Place); err != nil {
			return nil, nil, nil, nil, err
		}
	}
	ps := x.Places
	if ps == nil {
		ps = []blocks.Place{}
	}
	if places, err = json.Marshal(ps); err != nil {
		return nil, nil, nil, nil, err
	}
	return points, menus, place, places, nil
}

const reviewColumns = `r.review_id, r.owner_user_id, r.status, r.store_name, r.points, r.menus, r.place, r.location, r.concept_id,
	(SELECT c.name FROM yu_review_concept c WHERE c.concept_id = r.concept_id), r.category, r.sponsor_code_html,
	r.sponsor_template_id, r.sponsor_code_value, (SELECT t.name FROM yu_review_sponsor_template t WHERE t.template_id = r.sponsor_template_id),
	r.extra_request, r.drafting_yn, r.draft_started_at, r.draft_error, r.create_dt, r.modify_dt,
	(SELECT count(*) FROM yu_review_photo p WHERE p.review_id = r.review_id),
	(SELECT max(version) FROM yu_review_draft d WHERE d.review_id = r.review_id AND d.deleted_yn = 'N'),
	(SELECT max(create_dt) FROM yu_review_draft d WHERE d.review_id = r.review_id AND d.deleted_yn = 'N'), r.post_type, r.places,
	` + openClaims + `, ` + postedTwice + `, ` + standingColumns

/*
openClaims and postedTwice are all a read needs of the review's publish claims (publishUnknown):
when each one without an outcome was taken, and whether two went out.
*/
const (
	openClaims  = `ARRAY(SELECT c.claim_dt FROM yu_review_publish_claim c WHERE c.review_id = r.review_id AND c.result IS NULL)`
	postedTwice = `EXISTS (SELECT 1 FROM yu_review_publish_claim c WHERE c.review_id = r.review_id AND c.twice_yn = 'Y')`
)

/* standingColumns are the columns of a standing, in the order dest takes them. */
const standingColumns = `status, scheduled_dt, published_dt, published_by`

/* dest is where standingColumns are scanned; inKST must follow. */
func (s *standing) dest() []any {
	return []any{&s.status, &s.scheduledAt, &s.publishedAt, &s.publishedBy}
}

/* inKST finishes a scan of standingColumns: the times are Korea's wall clock. */
func (s *standing) inKST() {
	s.scheduledAt, s.publishedAt = post.InKST(s.scheduledAt), post.InKST(s.publishedAt)
}

func scanReview(row pgx.Row) (Review, error) {
	var x Review
	var points, menus, place, places []byte
	var p publication
	var open []time.Time
	var twice bool
	if err := row.Scan(append([]any{&x.ReviewID, &x.OwnerUserID, &x.Status, &x.StoreName, &points, &menus, &place, &x.Location, &x.ConceptID, &x.ConceptName,
		&x.Category, &x.SponsorCode, &x.SponsorTemplateID, &x.SponsorCodeValue, &x.SponsorTemplateName,
		&x.ExtraRequest, &x.DraftingYn, &x.DraftStartedAt, &x.DraftError, &x.CreatedAt, &x.ModifiedAt, &x.PhotoCount, &x.LatestDraft, &x.LatestDraftAt,
		&x.PostType, &places, &open, &twice}, p.dest()...)...); err != nil {
		return x, err
	}
	p.inKST()
	for _, at := range open {
		p.claims = append(p.claims, publishClaim{claimedAt: *post.InKST(&at)})
	}
	if twice {
		p.claims = append(p.claims, publishClaim{result: ResultPublished, twice: true})
	}
	x.setPublication(p, now())
	x.SponsoredYn = sponsoredYn(x.SponsorCode)
	x.DraftStartedAt = post.InKST(x.DraftStartedAt)
	x.LatestDraftAt = post.InKST(x.LatestDraftAt)
	x.CreatedAt = *post.InKST(&x.CreatedAt)
	x.ModifiedAt = *post.InKST(&x.ModifiedAt)
	if err := json.Unmarshal(points, &x.Points); err != nil {
		return x, err
	}
	if x.Points == nil {
		x.Points = []string{}
	}
	if err := json.Unmarshal(menus, &x.Menus); err != nil {
		return x, err
	}
	if x.Menus == nil {
		x.Menus = []blocks.Menu{}
	}
	if place != nil {
		x.Place = &blocks.Place{}
		if err := json.Unmarshal(place, x.Place); err != nil {
			return x, err
		}
	}
	if err := json.Unmarshal(places, &x.Places); err != nil {
		return x, err
	}
	if x.Places == nil {
		x.Places = []blocks.Place{}
	}
	return x, nil
}

// Reviews lists one owner's reviews, or everyone's when owner is empty, newest first; only those
// in statuses when it is not empty. A schedule that passed counts as PUBLISHED though its row may
// still say SCHEDULED, so asking for PUBLISHED reads both and the status worked out decides.
func (r *Repository) Reviews(ctx context.Context, owner string, statuses []string) ([]Review, error) {
	stored := append([]string{}, statuses...)
	if slices.Contains(statuses, StatusPublished) {
		stored = append(stored, StatusScheduled)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+reviewColumns+` FROM yu_review r
		WHERE ($1 = '' OR r.owner_user_id = $1) AND (cardinality($2::text[]) = 0 OR r.status = ANY($2::text[]))
		ORDER BY r.create_dt DESC, r.review_id DESC`, owner, stored)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Review, error) { return scanReview(row) })
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(out, func(x Review) bool { return len(statuses) > 0 && !slices.Contains(statuses, x.Status) }), nil
}

// Review returns one review, or nil.
func (r *Repository) Review(ctx context.Context, id string) (*Review, error) {
	x, err := scanReview(r.pool.QueryRow(ctx, `SELECT `+reviewColumns+` FROM yu_review r WHERE r.review_id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &x, nil
}

/*
lock takes the review row for the rest of tx and checks it may still change: not confirmed and,
when photos move, no generation running (the writer is reading the photo names).
*/
func lock(ctx context.Context, tx pgx.Tx, id string, needIdle bool) error {
	var status, drafting string
	err := tx.QueryRow(ctx, `SELECT status, drafting_yn FROM yu_review WHERE review_id = $1 FOR UPDATE`, id).Scan(&status, &drafting)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReviewNotFound
	}
	if err != nil {
		return err
	}
	if status != StatusUploaded && status != StatusDrafted {
		return ErrConfirmed
	}
	if needIdle && drafting == "Y" {
		return ErrDrafting
	}
	return nil
}

func (r *Repository) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateReview saves what the owner gave on a review that is not confirmed. A new post type is
// checked under the review's lock (retype).
func (r *Repository) UpdateReview(ctx context.Context, x Review, actor string) error {
	points, menus, place, places, err := inputJSON(x)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, x.ReviewID, false); err != nil {
			return err
		}
		if err := retype(ctx, tx, x); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE yu_review SET store_name = $2, points = $3, menus = $4, place = $5, location = $6, concept_id = $7,
			sponsored_yn = $8, category = $9, sponsor_code_html = $10, extra_request = $11, modifier = $12, modify_dt = $13,
			sponsor_template_id = $14, sponsor_code_value = $15, post_type = $16, places = $17
		WHERE review_id = $1`,
			x.ReviewID, x.StoreName, points, menus, place, x.Location, x.ConceptID, sponsoredYn(x.SponsorCode), x.Category,
			x.SponsorCode, x.ExtraRequest, actor, now(), x.SponsorTemplateID, x.SponsorCodeValue, postTypeOf(x), places)
		if err != nil {
			return err
		}
		return untagGone(ctx, tx, x, actor)
	})
}

/*
retype checks a new post type of the locked review x and makes room for it: a review with a draft
(not a deleted one) or one being made keeps its type (REVIEW046), and the photo analyses made for
the old type are forgotten. The same type changes nothing.
*/
func retype(ctx context.Context, tx pgx.Tx, x Review) error {
	var was, drafting string
	var drafted bool
	if err := tx.QueryRow(ctx, `SELECT post_type, drafting_yn,
			EXISTS (SELECT 1 FROM yu_review_draft d WHERE d.review_id = r.review_id AND d.deleted_yn = 'N')
		FROM yu_review r WHERE review_id = $1`, x.ReviewID).Scan(&was, &drafting, &drafted); err != nil {
		return err
	}
	if was == postTypeOf(x) {
		return nil
	}
	if drafting == "Y" {
		return ErrPostTypeDrafting
	}
	if drafted {
		return ErrPostTypeDrafted
	}
	_, err := tx.Exec(ctx, `UPDATE yu_review_photo SET analysis = NULL, analysis_at = NULL WHERE review_id = $1`, x.ReviewID)
	return err
}

/*
untagGone clears the menu tag of the review's photos tagged with a dish its menus no longer hold;
NoMenu tags stay.
*/
func untagGone(ctx context.Context, tx pgx.Tx, x Review, actor string) error {
	names := []string{}
	for _, m := range x.Menus {
		names = append(names, m.Name)
	}
	if _, err := tx.Exec(ctx, `UPDATE yu_review_photo SET menu_tag = NULL, modifier = $4, modify_dt = $5
		WHERE review_id = $1 AND menu_tag IS NOT NULL AND menu_tag <> $2 AND NOT (menu_tag = ANY($3::text[]))`,
		x.ReviewID, blocks.NoMenu, names, actor, now()); err != nil {
		return err
	}
	/* The analysis's dish goes the same way: it was one of the menus the model was given. */
	_, err := tx.Exec(ctx, `UPDATE yu_review_photo SET analysis = jsonb_set(analysis, '{menu}', 'null'::jsonb)
		WHERE review_id = $1 AND analysis IS NOT NULL AND analysis->>'menu' IS NOT NULL AND NOT (analysis->>'menu' = ANY($2::text[]))`,
		x.ReviewID, names)
	return err
}

// Photos lists a review's photos in order.
func (r *Repository) Photos(ctx context.Context, reviewID string) ([]Photo, error) {
	return photosOf(ctx, r.pool, reviewID)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func photosOf(ctx context.Context, q querier, reviewID string) ([]Photo, error) {
	rows, err := q.Query(ctx, `SELECT photo_id, sort_order, object_key, original_name, content_type, file_size, caption, sha256, menu_tag,
			analysis, analysis_at, kind_override, use_override, taken_at
		FROM yu_review_photo WHERE review_id = $1 ORDER BY sort_order`, reviewID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Photo, error) {
		var p Photo
		var analysis []byte
		if err := row.Scan(&p.PhotoID, &p.SortOrder, &p.ObjectKey, &p.OriginalName, &p.ContentType, &p.Size, &p.Caption, &p.SHA256, &p.Menu,
			&analysis, &p.AnalysisAt, &p.Kind, &p.Use, &p.TakenAt); err != nil {
			return p, err
		}
		if analysis != nil {
			var a vision.Analysis
			if err := json.Unmarshal(analysis, &a); err != nil {
				return p, err
			}
			p.Analysis = &a
		}
		return p, nil
	})
}

// SaveAnalysis keeps one photo's analysis and when it was made. A photo deleted meanwhile is skipped.
func (r *Repository) SaveAnalysis(ctx context.Context, reviewID, photoID string, a vision.Analysis) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `UPDATE yu_review_photo SET analysis = $3, analysis_at = $4 WHERE review_id = $1 AND photo_id = $2`,
		reviewID, photoID, raw, now())
	return err
}

// ClearAnalysis forgets the analysis of every photo of the review, so the next run reads them all again.
func (r *Repository) ClearAnalysis(ctx context.Context, reviewID string) error {
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_photo SET analysis = NULL, analysis_at = NULL WHERE review_id = $1`, reviewID)
	return err
}

// AddPhotos appends photos after the last one, unless that would pass max.
func (r *Repository) AddPhotos(ctx context.Context, reviewID string, photos []Photo, max int, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		var count, last int
		if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(max(sort_order), 0) FROM yu_review_photo WHERE review_id = $1`,
			reviewID).Scan(&count, &last); err != nil {
			return err
		}
		if count+len(photos) > max {
			return ErrPhotoCount
		}
		at := now()
		for i, p := range photos {
			if _, err := tx.Exec(ctx, `INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name,
					content_type, file_size, caption, sha256, creator, create_dt, modifier, modify_dt, taken_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $10, $11, $12)`,
				p.PhotoID, reviewID, last+i+1, p.ObjectKey, p.OriginalName, p.ContentType, p.Size, p.Caption, p.SHA256, actor, at, p.TakenAt); err != nil {
				return err
			}
		}
		return touch(ctx, tx, reviewID, actor)
	})
}

func touch(ctx context.Context, tx pgx.Tx, reviewID, actor string) error {
	_, err := tx.Exec(ctx, `UPDATE yu_review SET modifier = $2, modify_dt = $3 WHERE review_id = $1`, reviewID, actor, now())
	return err
}

/*
renumber gives the photos the orders 1..n in the order of ids, and rewrites the image blocks of
the review's DRAFT drafts so they keep pointing at the same photos under their new names. The
unique (review_id, sort_order) constraint is deferred, so the swaps never collide mid-way.
*/
func renumber(ctx context.Context, tx pgx.Tx, reviewID string, before []Photo, ids []string, actor string) error {
	byID := map[string]Photo{}
	for _, p := range before {
		byID[p.PhotoID] = p
	}
	rename := map[string]string{}
	at := now()
	for i, id := range ids {
		p := byID[id]
		if p.SortOrder != i+1 {
			if _, err := tx.Exec(ctx, `UPDATE yu_review_photo SET sort_order = $3, modifier = $4, modify_dt = $5
				WHERE review_id = $1 AND photo_id = $2`, reviewID, id, i+1, actor, at); err != nil {
				return err
			}
		}
		old, cur := FileName(p.SortOrder, p.OriginalName, p.ContentType), FileName(i+1, p.OriginalName, p.ContentType)
		if old != cur {
			rename[old] = cur
		}
	}
	if len(rename) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT version, blocks FROM yu_review_draft WHERE review_id = $1 AND status = 'DRAFT' AND deleted_yn = 'N'`, reviewID)
	if err != nil {
		return err
	}
	type draftBlocks struct {
		version int
		blocks  []blocks.Block
	}
	drafts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (draftBlocks, error) {
		var d draftBlocks
		var raw []byte
		if err := row.Scan(&d.version, &raw); err != nil {
			return d, err
		}
		if err := json.Unmarshal(raw, &d.blocks); err != nil {
			return d, err
		}
		d.blocks = blocks.LegacyDropped(d.blocks)
		return d, nil
	})
	if err != nil {
		return err
	}
	for _, d := range drafts {
		changed := false
		for i, b := range d.blocks {
			if n, ok := rename[b.File]; ok && blocks.IsPhoto(b.Type) {
				d.blocks[i].File = n
				changed = true
			}
			for j, f := range b.Files {
				if n, ok := rename[f]; ok && blocks.IsPhoto(b.Type) {
					d.blocks[i].Files[j] = n
					changed = true
				}
			}
		}
		if !changed {
			continue
		}
		raw, err := json.Marshal(d.blocks)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE yu_review_draft SET blocks = $3, modifier = $4, modify_dt = $5
			WHERE review_id = $1 AND version = $2`, reviewID, d.version, raw, actor, at); err != nil {
			return err
		}
	}
	return nil
}

// ReorderPhotos sets the order; order must hold every photo id of the review exactly once.
func (r *Repository) ReorderPhotos(ctx context.Context, reviewID string, order []string, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		before, err := photosOf(ctx, tx, reviewID)
		if err != nil {
			return err
		}
		if len(order) != len(before) {
			return ErrBadOrder
		}
		have := map[string]bool{}
		for _, p := range before {
			have[p.PhotoID] = true
		}
		for _, id := range order {
			if !have[id] {
				return ErrBadOrder
			}
			delete(have, id)
		}
		if err := renumber(ctx, tx, reviewID, before, order, actor); err != nil {
			return err
		}
		return touch(ctx, tx, reviewID, actor)
	})
}

/*
UpdatePhoto sets one photo's caption and menu tag, each only when its Set flag is on. A dish tag
must still be one of the review's menus under the review's lock, so a menus change that drops it
cannot slip in between the service's check and this write.
*/
func (r *Repository) UpdatePhoto(ctx context.Context, reviewID, photoID string, e PhotoEdit, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, false); err != nil {
			return err
		}
		if e.SetMenu && e.Menu != nil && *e.Menu != blocks.NoMenu {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM yu_review r, jsonb_array_elements(r.menus) m
				WHERE r.review_id = $1 AND m->>'name' = $2)`, reviewID, *e.Menu).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return errMenuTag()
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE yu_review_photo SET caption = CASE WHEN $3::boolean THEN $4::varchar ELSE caption END,
				menu_tag = CASE WHEN $5::boolean THEN $6::varchar ELSE menu_tag END,
				kind_override = CASE WHEN $9::boolean THEN $10::varchar ELSE kind_override END,
				use_override = CASE WHEN $11::boolean THEN $12::varchar ELSE use_override END, modifier = $7, modify_dt = $8
			WHERE review_id = $1 AND photo_id = $2`, reviewID, photoID, e.SetCaption, e.Caption, e.SetMenu, e.Menu, actor, now(),
			e.SetKind, e.Kind, e.SetUse, e.Use)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrPhotoNotFound
		}
		return nil
	})
}

// DeletePhoto removes one photo row and closes the gap in the order. It returns the row so the
// caller can remove the file.
func (r *Repository) DeletePhoto(ctx context.Context, reviewID, photoID, actor string) (*Photo, error) {
	var gone *Photo
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		before, err := photosOf(ctx, tx, reviewID)
		if err != nil {
			return err
		}
		var rest []Photo
		var keep []string
		for _, p := range before {
			if p.PhotoID == photoID {
				gone = &p
				continue
			}
			rest = append(rest, p)
			keep = append(keep, p.PhotoID)
		}
		if gone == nil {
			return ErrPhotoNotFound
		}
		/* The foreign key clears only cover_photo_id, and auto_cover_photo_id left alone would read as taken off by hand. */
		if _, err := tx.Exec(ctx, `UPDATE yu_review_draft SET cover_photo_id = NULL, auto_cover_photo_id = NULL
			WHERE review_id = $1 AND cover_photo_id = $2`, reviewID, photoID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM yu_review_photo WHERE review_id = $1 AND photo_id = $2`, reviewID, photoID); err != nil {
			return err
		}
		if err := renumber(ctx, tx, reviewID, rest, keep, actor); err != nil {
			return err
		}
		return touch(ctx, tx, reviewID, actor)
	})
	return gone, err
}

// StartDrafting marks a generation running. One per review: a second answers ErrDrafting.
func (r *Repository) StartDrafting(ctx context.Context, reviewID, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		at := now()
		_, err := tx.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'Y', draft_started_at = $2, draft_error = NULL,
			modifier = $3, modify_dt = $2 WHERE review_id = $1`, reviewID, at, actor)
		return err
	})
}

/*
FinishDrafting ends a generation, with the reason when it failed. With notifications on, a failure
also tells the owner, in the same transaction as the reason. A review that was no longer drafting
(its failure is already recorded) gets no second notification. A notification that cannot be
written is skipped (enqueue): the reason is recorded all the same.
*/
func (r *Repository) FinishDrafting(ctx context.Context, reviewID string, message *string) error {
	const finish = `UPDATE yu_review SET drafting_yn = 'N', draft_error = $2, modifier = $3, modify_dt = $4 WHERE review_id = $1`
	if !r.notify || message == nil {
		_, err := r.pool.Exec(ctx, finish, reviewID, message, generatorActor, now())
		return err
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		s, drafting, err := subject(ctx, tx, reviewID)
		if err != nil || s == nil {
			return err
		}
		if _, err := tx.Exec(ctx, finish, reviewID, message, generatorActor, now()); err != nil {
			return err
		}
		if drafting == "Y" {
			enqueue(ctx, tx, reviewID, draftFailedEvent(*s))
		}
		return nil
	})
}

/*
FailInterrupted ends generations a stopped process started before the given time and left running. With notifications on, each
owner is told their draft failed, in the same transaction. A notification that cannot be written
is skipped (enqueue) and the generation is closed all the same.
*/
func (r *Repository) FailInterrupted(ctx context.Context, before time.Time) (int64, error) {
	const fail = `UPDATE yu_review SET drafting_yn = 'N', draft_error = '서버가 다시 시작되어 중단됨',
		modifier = $1, modify_dt = $2
		WHERE drafting_yn = 'Y' AND (draft_started_at IS NULL OR draft_started_at < $3)`
	if !r.notify {
		tag, err := r.pool.Exec(ctx, fail, generatorActor, now(), before.In(post.KST))
		return tag.RowsAffected(), err
	}
	var n int64
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, fail+` RETURNING review_id, owner_user_id, store_name, draft_started_at, post_type`, generatorActor, now(), before.In(post.KST))
		if err != nil {
			return err
		}
		failed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (draftSubject, error) {
			var s draftSubject
			err := row.Scan(&s.reviewID, &s.owner, &s.storeName, &s.startedAt, &s.postType)
			return s, err
		})
		if err != nil {
			return err
		}
		for _, s := range failed {
			enqueue(ctx, tx, s.reviewID, draftFailedEvent(s))
		}
		n = int64(len(failed))
		return nil
	})
	return n, err
}

// SaveDraft stores a new version and moves an UPLOADED review to DRAFTED. Its number is one past
// every version the review ever had, deleted ones too, so a number is never used twice. With
// notifications on, the owner is told the version is ready in the same transaction: no draft, no
// notification. The other way round does not hold: a notification that cannot be written is
// skipped (enqueue) and the version is saved.
func (r *Repository) SaveDraft(ctx context.Context, d Draft, actor string) (int, error) {
	raw, err := json.Marshal(d.Blocks)
	if err != nil {
		return 0, err
	}
	report, err := json.Marshal(d.Report)
	if err != nil {
		return 0, err
	}
	tags, err := tagsJSON(d.Tags)
	if err != nil {
		return 0, err
	}
	var version int
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, d.ReviewID, false); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(version), 0) + 1 FROM yu_review_draft WHERE review_id = $1`,
			d.ReviewID).Scan(&version); err != nil {
			return err
		}
		at := now()
		if _, err := tx.Exec(ctx, `INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, rounds,
				style_guide_version, concept_id, status, tags, cover_photo_id, auto_cover_photo_id, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'DRAFT', $12, $13, $14, $10, $11, $10, $11)`,
			ids.NewULID(), d.ReviewID, version, truncate(d.Title, blocks.MaxTitle), raw, report, d.Rounds, d.StyleGuideVersion,
			d.ConceptID, actor, at, tags, d.CoverPhotoID, d.AutoCoverPhotoID); err != nil {
			return err
		}
		if r.notify {
			s, _, err := subject(ctx, tx, d.ReviewID)
			if err != nil {
				return err
			}
			if s != nil {
				enqueue(ctx, tx, d.ReviewID, draftDoneEvent(*s, version))
			}
		}
		_, err := tx.Exec(ctx, `UPDATE yu_review SET status = 'DRAFTED', modifier = $2, modify_dt = $3
			WHERE review_id = $1 AND status = 'UPLOADED'`, d.ReviewID, actor, at)
		return err
	})
	return version, err
}

const draftColumns = `review_id, version, status, title, rounds, style_guide_version, concept_id, create_dt, modify_dt,
	editor_report->'usage'->'total', editor_report->'ownerFeedback', tags, cover_photo_id, auto_cover_photo_id`

func scanDraft(row pgx.Row, full bool) (Draft, error) {
	var d Draft
	var raw, report, total, feedback, tags []byte
	dest := []any{&d.ReviewID, &d.Version, &d.Status, &d.Title, &d.Rounds, &d.StyleGuideVersion, &d.ConceptID, &d.CreatedAt, &d.ModifiedAt,
		&total, &feedback, &tags, &d.CoverPhotoID, &d.AutoCoverPhotoID}
	if full {
		dest = append(dest, &raw, &report)
	}
	if err := row.Scan(dest...); err != nil {
		return d, err
	}
	d.CreatedAt = *post.InKST(&d.CreatedAt)
	d.ModifiedAt = *post.InKST(&d.ModifiedAt)
	d.Tags = []string{}
	if err := json.Unmarshal(tags, &d.Tags); err != nil || d.Tags == nil {
		d.Tags = []string{}
	}
	if len(total) > 0 && string(total) != "null" {
		d.UsageTotal = &llm.UsageTotal{}
		if err := json.Unmarshal(total, d.UsageTotal); err != nil {
			return d, err
		}
	}
	if len(feedback) > 0 && string(feedback) != "null" {
		var of compose.OwnerFeedback
		if err := json.Unmarshal(feedback, &of); err != nil {
			return d, err
		}
		d.OwnerFeedback = feedbackSummary(&of)
	}
	if !full {
		return d, nil
	}
	d.Report = &compose.Report{}
	if err := json.Unmarshal(report, d.Report); err != nil {
		return d, err
	}
	if err := json.Unmarshal(raw, &d.Blocks); err != nil {
		return d, err
	}
	d.Blocks = blocks.LegacyDropped(d.Blocks)
	return d, nil
}

// Drafts lists a review's drafts without blocks, newest first.
func (r *Repository) Drafts(ctx context.Context, reviewID string) ([]Draft, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+draftColumns+` FROM yu_review_draft WHERE review_id = $1 AND deleted_yn = 'N'
		ORDER BY version DESC`, reviewID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Draft, error) { return scanDraft(row, false) })
}

// Draft returns one version with blocks and report, or nil; a deleted version is nil too.
func (r *Repository) Draft(ctx context.Context, reviewID string, version int) (*Draft, error) {
	return r.draft(ctx, reviewID, version, `AND deleted_yn = 'N'`)
}

// ChainDraft is Draft with the deleted versions too, whose report holds only ownerFeedback: the
// feedback chain reads it, so deleting a version in the middle does not cut the chain.
func (r *Repository) ChainDraft(ctx context.Context, reviewID string, version int) (*Draft, error) {
	return r.draft(ctx, reviewID, version, "")
}

func (r *Repository) draft(ctx context.Context, reviewID string, version int, and string) (*Draft, error) {
	d, err := scanDraft(r.pool.QueryRow(ctx, `SELECT `+draftColumns+`, blocks, editor_report FROM yu_review_draft
		WHERE review_id = $1 AND version = $2 `+and, reviewID, version), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// UpdateDraft saves the owner's edit of a DRAFT.
func (r *Repository) UpdateDraft(ctx context.Context, d Draft, actor string) error {
	raw, err := json.Marshal(d.Blocks)
	if err != nil {
		return err
	}
	report, err := json.Marshal(d.Report)
	if err != nil {
		return err
	}
	tags, err := tagsJSON(d.Tags)
	if err != nil {
		return err
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, d.ReviewID, false); err != nil {
			return err
		}
		if err := draftIs(ctx, tx, d.ReviewID, d.Version); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE yu_review_draft SET title = $3, blocks = $4, editor_report = $5, tags = $8, cover_photo_id = $9,
				auto_cover_photo_id = $10, modifier = $6, modify_dt = $7
			WHERE review_id = $1 AND version = $2`, d.ReviewID, d.Version, d.Title, raw, report, actor, now(), tags, d.CoverPhotoID, d.AutoCoverPhotoID)
		return err
	})
}

/* tagsJSON is a draft's tags as the tags column keeps them, [] for none. */
func tagsJSON(tags []string) ([]byte, error) {
	if tags == nil {
		tags = []string{}
	}
	return json.Marshal(tags)
}

// ConfirmDraft makes the draft and its review CONFIRMED in one step.
func (r *Repository) ConfirmDraft(ctx context.Context, reviewID string, version int, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		if err := draftIs(ctx, tx, reviewID, version); err != nil {
			return err
		}
		at := now()
		if _, err := tx.Exec(ctx, `UPDATE yu_review_draft SET status = 'CONFIRMED', modifier = $3, modify_dt = $4
			WHERE review_id = $1 AND version = $2`, reviewID, version, actor, at); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE yu_review SET status = 'CONFIRMED', modifier = $2, modify_dt = $3 WHERE review_id = $1`,
			reviewID, actor, at)
		return err
	})
}

/*
draftIs checks, under the review's lock tx already holds, that the version is a DRAFT that is
not deleted: REVIEW011 when it is gone or deleted, REVIEW012 when it is confirmed.
*/
func draftIs(ctx context.Context, tx pgx.Tx, reviewID string, version int) error {
	var status, deleted string
	err := tx.QueryRow(ctx, `SELECT status, deleted_yn FROM yu_review_draft WHERE review_id = $1 AND version = $2 FOR UPDATE`,
		reviewID, version).Scan(&status, &deleted)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && deleted == "Y") {
		return ErrDraftNotFound
	}
	if err != nil {
		return err
	}
	if status != DraftDraft {
		return ErrConfirmed
	}
	return nil
}

/*
DeleteDraft deletes a DRAFT version under the review's lock: the review may not be confirmed
(REVIEW012) or drafting (REVIEW017), and the version must be a DRAFT that is not deleted yet
(REVIEW011, REVIEW012). The row stays with deleted_yn Y and only its ownerFeedback, so its number
is not used again and a later version's feedback chain still reads through it. A DRAFTED review
left with no version goes back to UPLOADED.
*/
func (r *Repository) DeleteDraft(ctx context.Context, reviewID string, version int, actor string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, reviewID, true); err != nil {
			return err
		}
		if err := draftIs(ctx, tx, reviewID, version); err != nil {
			return err
		}
		at := now()
		if _, err := tx.Exec(ctx, `UPDATE yu_review_draft SET deleted_yn = 'Y', title = '', blocks = '[]'::jsonb, tags = '[]'::jsonb,
				cover_photo_id = NULL, auto_cover_photo_id = NULL,
				editor_report = CASE WHEN editor_report->'ownerFeedback' IS NULL THEN '{}'::jsonb
					ELSE jsonb_build_object('ownerFeedback', editor_report->'ownerFeedback') END,
				modifier = $3, modify_dt = $4
			WHERE review_id = $1 AND version = $2`, reviewID, version, actor, at); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE yu_review SET status = 'UPLOADED', modifier = $2, modify_dt = $3
			WHERE review_id = $1 AND status = 'DRAFTED'
				AND NOT EXISTS (SELECT 1 FROM yu_review_draft d WHERE d.review_id = $1 AND d.deleted_yn = 'N')`, reviewID, actor, at)
		if err != nil {
			return err
		}
		return touch(ctx, tx, reviewID, actor)
	})
}

/*
DeleteReview removes a review and everything under it in one transaction, its row locked first:
the desktop app's save results, the drafts, the photos, then the review. A review whose draft is
being made is REVIEW017 and a missing one REVIEW009. Whatever status it is in, it goes; the
Claude call log (yu_llm_call) and a post already on Naver are not touched. The bucket files are the
caller's, after the commit.
*/
func (r *Repository) DeleteReview(ctx context.Context, reviewID string) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var drafting string
		err := tx.QueryRow(ctx, `SELECT drafting_yn FROM yu_review WHERE review_id = $1 FOR UPDATE`, reviewID).Scan(&drafting)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReviewNotFound
		}
		if err != nil {
			return err
		}
		if drafting == "Y" {
			return ErrDrafting
		}
		for _, table := range []string{"yu_review_save_result", "yu_review_draft", "yu_review_photo", "yu_review"} {
			if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE review_id = $1`, reviewID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ConfirmedDraft is the review's CONFIRMED draft with its blocks, or nil.
func (r *Repository) ConfirmedDraft(ctx context.Context, reviewID string) (*Draft, error) {
	d, err := scanDraft(r.pool.QueryRow(ctx, `SELECT `+draftColumns+`, blocks, editor_report FROM yu_review_draft
		WHERE review_id = $1 AND status = 'CONFIRMED' AND deleted_yn = 'N'`, reviewID), true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// SetPhotoSHA256 keeps the SHA-256 of a photo uploaded before it was kept. A kept one stays.
func (r *Repository) SetPhotoSHA256(ctx context.Context, reviewID, photoID, sum string) error {
	_, err := r.pool.Exec(ctx, `UPDATE yu_review_photo SET sha256 = $3 WHERE review_id = $1 AND photo_id = $2 AND sha256 IS NULL`,
		reviewID, photoID, sum)
	return err
}

/*
changePublication applies change to where the review stands with Naver, under the review's row lock,
so of two requests at once the second sees what the first left. at is the one time change should
use. Only what change made different is written: the review's row, a new claim, a claim's outcome.
*/
func (r *Repository) changePublication(ctx context.Context, reviewID, actor string,
	change func(tx pgx.Tx, was publication, at time.Time) (publication, error)) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		var was publication
		err := tx.QueryRow(ctx, `SELECT `+standingColumns+` FROM yu_review WHERE review_id = $1 FOR UPDATE`, reviewID).
			Scan(was.dest()...)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReviewNotFound
		}
		if err != nil {
			return err
		}
		was.inKST()
		if was.claims, err = publishClaims(ctx, tx, reviewID); err != nil {
			return err
		}
		at := now()
		p, err := change(tx, was, at)
		if err != nil {
			return err
		}
		if err := keepClaims(ctx, tx, reviewID, was.claims, p.claims, actor, at); err != nil {
			return err
		}
		if p.standing == was.standing {
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE yu_review SET status = $2, scheduled_dt = $3, published_dt = $4, published_by = $5,
				modifier = $6, modify_dt = $7
			WHERE review_id = $1`,
			reviewID, p.status, p.scheduledAt, p.publishedAt, p.publishedBy, actor, at)
		return err
	})
}

/* publishClaims are the review's publish claims, oldest first. */
func publishClaims(ctx context.Context, tx pgx.Tx, reviewID string) ([]publishClaim, error) {
	rows, err := tx.Query(ctx, `SELECT claim_id, claim_dt, COALESCE(result, ''), result_dt, undone_yn = 'Y', twice_yn = 'Y'
		FROM yu_review_publish_claim WHERE review_id = $1 ORDER BY claim_dt, claim_id`, reviewID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (publishClaim, error) {
		var c publishClaim
		err := row.Scan(&c.id, &c.claimedAt, &c.result, &c.resultAt, &c.undone, &c.twice)
		c.claimedAt, c.resultAt = *post.InKST(&c.claimedAt), post.InKST(c.resultAt)
		return c, err
	})
}

/* keepClaims writes the claims that differ from was. A change never drops or reorders one, and a new one is last. */
func keepClaims(ctx context.Context, tx pgx.Tx, reviewID string, was, claims []publishClaim, actor string, at time.Time) error {
	for i, c := range claims {
		if i < len(was) && c == was[i] {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO yu_review_publish_claim (claim_id, review_id, claim_dt, result, result_dt, undone_yn, twice_yn,
				creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9, $8, $9)
			ON CONFLICT (claim_id) DO UPDATE SET result = EXCLUDED.result, result_dt = EXCLUDED.result_dt, undone_yn = EXCLUDED.undone_yn,
				twice_yn = EXCLUDED.twice_yn, modifier = EXCLUDED.modifier, modify_dt = EXCLUDED.modify_dt`,
			c.id, reviewID, c.claimedAt, c.result, c.resultAt, ids.YN(c.undone), ids.YN(c.twice), actor, at); err != nil {
			return err
		}
	}
	return nil
}

/*
SaveResult keeps the desktop app's report under the review's row lock, so a confirm or another
report cannot slip in between: the version must be the confirmed draft's, and publication.report
decides what the report does to the review. It returns the review's status after.
*/
func (r *Repository) SaveResult(ctx context.Context, x SaveResult, actor string) (string, error) {
	var status string
	err := r.changePublication(ctx, x.ReviewID, actor, func(tx pgx.Tx, was publication, at time.Time) (publication, error) {
		p, err := was.report(x.ClaimID, x.Result, x.ScheduledAt, at)
		if err != nil {
			return p, err
		}
		var version int
		err = tx.QueryRow(ctx, `SELECT version FROM yu_review_draft WHERE review_id = $1 AND status = 'CONFIRMED'`, x.ReviewID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return p, ErrNotExportable
		}
		if err != nil {
			return p, err
		}
		if version != x.DraftVersion {
			return p, ErrDraftVersion
		}
		if _, err := tx.Exec(ctx, `INSERT INTO yu_review_save_result (result_id, review_id, draft_version, result, error_message,
				app_version, creator, create_dt, modifier, modify_dt)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8)`,
			x.ResultID, x.ReviewID, x.DraftVersion, x.Result, x.Error, x.AppVersion, actor, x.CreatedAt); err != nil {
			return p, err
		}
		status = p.at(at).status
		if x.Result == ResultSaved {
			return p, touch(ctx, tx, x.ReviewID, actor)
		}
		return p, nil
	})
	return status, err
}

// ClaimPublish takes the review for one publish as claimID (publication.claim) and returns when it did.
func (r *Repository) ClaimPublish(ctx context.Context, reviewID, claimID, actor string) (time.Time, error) {
	var claimed time.Time
	err := r.changePublication(ctx, reviewID, actor, func(_ pgx.Tx, p publication, at time.Time) (publication, error) {
		claimed = at
		return p.claim(claimID, at)
	})
	return claimed, err
}

// MarkPublished marks the review as published by hand (publication.mark).
func (r *Repository) MarkPublished(ctx context.Context, reviewID, actor string) error {
	return r.changePublication(ctx, reviewID, actor, func(_ pgx.Tx, p publication, at time.Time) (publication, error) { return p.mark(at) })
}

// UnmarkPublished takes the schedule or the publish back (publication.unmark), to SAVED when the
// desktop app ever reported a save.
func (r *Repository) UnmarkPublished(ctx context.Context, reviewID, actor string) error {
	return r.changePublication(ctx, reviewID, actor, func(tx pgx.Tx, p publication, at time.Time) (publication, error) {
		var saved bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM yu_review_save_result WHERE review_id = $1 AND result = 'SAVED')`,
			reviewID).Scan(&saved); err != nil {
			return p, err
		}
		return p.unmark(saved, at)
	})
}

// PublishDue writes what publication.at works out to every review whose schedule has passed.
func (r *Repository) PublishDue(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE yu_review SET status = 'PUBLISHED', published_dt = scheduled_dt, published_by = 'SCHEDULE'
		WHERE status = 'SCHEDULED' AND scheduled_dt <= $1`, now())
	return tag.RowsAffected(), err
}

// ApprovedGuide is the APPROVED style guide, or nil.
func (r *Repository) ApprovedGuide(ctx context.Context) (*Guide, error) {
	var g Guide
	err := r.pool.QueryRow(ctx, `SELECT version, content FROM yu_review_style_guide WHERE status = 'APPROVED'`).Scan(&g.Version, &g.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

/*
ActiveConcept is the live version of the concept conceptID belongs to: a review keeps the id of
the version the owner picked, and an edit since then makes a newer one live. Nil when the
concept was archived as a whole or the id is unknown.
*/
func (r *Repository) ActiveConcept(ctx context.Context, conceptID string) (*blocks.Concept, error) {
	var c blocks.Concept
	err := r.pool.QueryRow(ctx, `SELECT a.concept_id, a.name, a.writer_prompt, a.editor_prompt
		FROM yu_review_concept picked JOIN yu_review_concept a ON a.origin_id = picked.origin_id AND a.status = 'ACTIVE'
		WHERE picked.concept_id = $1`, conceptID).Scan(&c.ID, &c.Name, &c.WriterPrompt, &c.EditorPrompt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SponsorTemplateHTML is the HTML of a live sponsor template, nil when there is no live one with that id.
func (r *Repository) SponsorTemplateHTML(ctx context.Context, templateID string) (*string, error) {
	var html string
	err := r.pool.QueryRow(ctx, `SELECT html FROM yu_review_sponsor_template WHERE template_id = $1 AND use_yn = 'Y'`, templateID).Scan(&html)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &html, nil
}

// DefaultConcept is the first live concept in the owner's order, nil when none is live.
func (r *Repository) DefaultConcept(ctx context.Context) (*blocks.Concept, error) {
	var c blocks.Concept
	err := r.pool.QueryRow(ctx, `SELECT concept_id, name, writer_prompt, editor_prompt FROM yu_review_concept
		WHERE status = 'ACTIVE' ORDER BY sort_order, concept_id LIMIT 1`).Scan(&c.ID, &c.Name, &c.WriterPrompt, &c.EditorPrompt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ConceptActive reports whether conceptID is a live concept version, the only kind a review may pick.
func (r *Repository) ConceptActive(ctx context.Context, conceptID string) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM yu_review_concept WHERE concept_id = $1 AND status = 'ACTIVE')`,
		conceptID).Scan(&ok)
	return ok, err
}

/*
SimilarPosts picks up to n collected posts as tone examples, in category when it is set (the
Naver category number). ORIGINAL first, then PIPELINE posts the owner rewrote a lot, then
UNKNOWN, then lightly edited PIPELINE, then GEMINI; newest first within each.
*/
func (r *Repository) SimilarPosts(ctx context.Context, category string, n int) ([]post.Post, error) {
	rows, err := r.pool.Query(ctx, `SELECT log_no, title, published_at, coalesce(category_no, ''), editor, blocks, source
		FROM yu_review_post WHERE ($1 = '' OR category_no = $1)
		ORDER BY CASE
				WHEN source = 'ORIGINAL' THEN 0
				WHEN source = 'PIPELINE' AND edit_ratio >= $3 THEN 1
				WHEN source = 'UNKNOWN' THEN 2
				WHEN source = 'PIPELINE' THEN 3
				ELSE 4 END,
			edit_ratio DESC NULLS LAST, published_at DESC NULLS LAST, post_id DESC
		LIMIT $2`, strings.TrimSpace(category), n, highEditRatio)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (post.Post, error) {
		var p post.Post
		var raw []byte
		if err := row.Scan(&p.LogNo, &p.Title, &p.PublishedAt, &p.CategoryNo, &p.Editor, &raw, &p.Source); err != nil {
			return p, err
		}
		p.PublishedAt = post.InKST(p.PublishedAt)
		return p, json.Unmarshal(raw, &p.Blocks)
	})
}
