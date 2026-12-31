package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

const itPublishOwner = "user-publish-owner"

/* insertConfirmed adds a made-up CONFIRMED review with one photo, its confirmed draft 1 and a DRAFT 2. */
func insertConfirmed(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO yu_review (review_id, owner_user_id, status, store_name, create_dt, modify_dt) VALUES ($1, '` + itPublishOwner + `', 'CONFIRMED', '지어낸 식당', now(), now())`,
		`INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, style_guide_version, status, create_dt, modify_dt)
			VALUES ('A' || substr($1, 2), $1, 1, '지어낸 글', '[]', '{}', 1, 'CONFIRMED', now(), now()), ('B' || substr($1, 2), $1, 2, '지어낸 글', '[]', '{}', 1, 'DRAFT', now(), now())`,
		`INSERT INTO yu_review_photo (photo_id, review_id, sort_order, object_key, original_name, content_type, file_size)
			VALUES ('P' || substr($1, 2), $1, 1, 'reviews/' || $1 || '/p', 'a.jpg', 'image/jpeg', 10)`,
	} {
		if _, err := pool.Exec(ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
}

type itPublication struct {
	Status           string     `json:"status"`
	ScheduledAt      *time.Time `json:"scheduledAt"`
	PublishedAt      *time.Time `json:"publishedAt"`
	PublishedBy      *string    `json:"publishedBy"`
	PublishUnknownYn string     `json:"publishUnknownYn"`
}

/*
TestIntegrationPublishState drives the publishing state over HTTP against a real Postgres: a claim
that many ask for at once is given once, one that ran out shows as unknown and is taken again, a
schedule reads as published from its time on (the status filter too) and the daily write puts it in
the row, every write stays refused under the row lock, and the mark and its undo. Made-up values.
*/
func TestIntegrationPublishState(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_publish")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	svc := reviews.NewService(ctx, repo, objectstore.NewLocal(t.TempDir()), nil, nil, BasePath+"/review", reviews.DraftSettings{},
		func(int, post.Post) string { return "" })
	mux := chi.NewRouter()
	mux.Route(BasePath+"/review", reviews.NewHandler(svc, everyoneIsMember{}).Routes)
	srv := httptest.NewServer(authheader.Optional(mux))
	defer srv.Close()
	call := userCaller(t, srv.URL)

	const id = "01JITPUBLISHSTATE000000001"
	const r = "/review/reviews/" + id
	insertConfirmed(t, ctx, pool, id)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	get := func() itPublication {
		t.Helper()
		var out struct {
			Data itPublication `json:"data"`
		}
		decode(t, call(itPublishOwner, "USER", http.MethodGet, r, nil, http.StatusOK), &out)
		return out.Data
	}
	listed := func(status string) bool {
		t.Helper()
		return strings.Contains(call(itPublishOwner, "USER", http.MethodGet, "/review/reviews?status="+status, nil, http.StatusOK), id)
	}
	refused := func(method, path string, body any, code string) {
		t.Helper()
		if out := call(itPublishOwner, "USER", method, path, body, http.StatusConflict); !strings.Contains(out, code) {
			t.Fatalf("%s %s = %s, want %s", method, path, out, code)
		}
	}
	claimID := ""
	report := func(result string, at *time.Time) map[string]any {
		b := map[string]any{"draftVersion": 1, "result": result, "appVersion": "0.2.0"}
		if result != "SAVED" {
			b["claimId"] = claimID
		}
		if at != nil {
			b["scheduledAt"] = at.Format(time.RFC3339)
		}
		return b
	}
	locked := func() {
		t.Helper()
		if err := repo.UpdateReview(ctx, reviews.Review{ReviewID: id, StoreName: "바뀐 이름"}, "it"); !isCode(err, "REVIEW012") {
			t.Fatalf("input = %v", err)
		}
		for what, err := range map[string]error{
			"new draft":    repo.StartDrafting(ctx, id, "it"),
			"edit draft":   repo.UpdateDraft(ctx, reviews.Draft{ReviewID: id, Version: 2}, "it"),
			"confirm":      repo.ConfirmDraft(ctx, id, 2, "it"),
			"delete draft": repo.DeleteDraft(ctx, id, 2, "it"),
			"add photo":    repo.AddPhotos(ctx, id, nil, 10, "it"),
			"order":        repo.ReorderPhotos(ctx, id, nil, "it"),
			"photo":        repo.UpdatePhoto(ctx, id, "P"+id[1:], reviews.PhotoEdit{}, "it"),
		} {
			if !isCode(err, "REVIEW012") {
				t.Fatalf("%s = %v, want REVIEW012", what, err)
			}
		}
		if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id}, "it"); !isCode(err, "REVIEW012") {
			t.Fatalf("a late draft = %v", err)
		}
		if _, err := repo.DeletePhoto(ctx, id, "P"+id[1:], "it"); !isCode(err, "REVIEW012") {
			t.Fatalf("delete photo = %v", err)
		}
	}

	claims := func() (won int) {
		t.Helper()
		errs, got := make([]error, 16), make([]reviews.PublishClaim, 16)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				<-start
				got[i], errs[i] = svc.ClaimPublish(ctx, reviews.Actor{ID: itPublishOwner}, id)
			})
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err == nil {
				won++
				claimID = got[i].ClaimID
			} else if !isCode(err, "REVIEW050") {
				t.Fatal(err)
			}
		}
		return won
	}
	if n := claims(); n != 1 {
		t.Fatalf("%d of the claims at once were given", n)
	}
	if got := get(); got.Status != "CONFIRMED" || got.PublishUnknownYn != "N" {
		t.Fatalf("claimed = %+v", got)
	}
	refused(http.MethodDelete, r+"/published", nil, "REVIEW050")
	first := claimID
	exec(`UPDATE yu_review_publish_claim SET claim_dt = claim_dt - interval '9 minutes' WHERE review_id = $1`, id)
	if n := claims(); n != 0 || get().PublishUnknownYn != "N" {
		t.Fatalf("a claim nine minutes old still holds, %d given", n)
	}
	exec(`UPDATE yu_review_publish_claim SET claim_dt = claim_dt - interval '1 minute' WHERE review_id = $1`, id)
	if got := get(); got.PublishUnknownYn != "Y" {
		t.Fatalf("a claim that ran out = %+v", got)
	}
	if n := claims(); n != 1 || get().PublishUnknownYn != "Y" {
		t.Fatalf("a claim that ran out gives way once, %d given, and stays unknown", n)
	}
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("SAVED", nil), http.StatusOK)
	old := report("FAILED", nil)
	delete(old, "claimId")
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", old, http.StatusOK)
	refused(http.MethodPost, r+"/publish-claims", nil, "REVIEW050")
	if get().PublishUnknownYn != "Y" {
		t.Fatal("a report without a claim leaves the unknown outcome")
	}
	second := claimID
	claimID = first
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("FAILED", nil), http.StatusOK)
	refused(http.MethodPost, r+"/publish-claims", nil, "REVIEW050")
	if get().PublishUnknownYn != "N" {
		t.Fatal("the first claim's own FAILED settles it")
	}
	claimID = "01JITNOTACLAIM000000000001"
	if out := call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("PUBLISHED", nil), http.StatusBadRequest); !strings.Contains(out, "claimId") {
		t.Fatalf("a claim nobody got = %s", out)
	}
	claimID = second
	locked()

	later := time.Now().Add(time.Hour).Truncate(time.Second)
	for range 2 {
		if out := call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("SCHEDULED", &later), http.StatusOK); !strings.Contains(out, `"reviewStatus":"SCHEDULED"`) {
			t.Fatalf("schedule = %s", out)
		}
	}
	if got := get(); got.Status != "SCHEDULED" || !got.ScheduledAt.Equal(later) || got.PublishedBy != nil || got.PublishUnknownYn != "N" {
		t.Fatalf("scheduled = %+v", got)
	}
	if !listed("SCHEDULED") || listed("PUBLISHED") || listed("CONFIRMED,SAVED") {
		t.Fatal("a schedule to come lists under SCHEDULED only")
	}
	refused(http.MethodGet, r+"/export", nil, "REVIEW028")
	refused(http.MethodPost, r+"/publish-claims", nil, "REVIEW028")
	refused(http.MethodPost, r+"/save-results", report("SAVED", nil), "REVIEW028")
	locked()
	if n, err := repo.PublishDue(ctx); err != nil || n != 0 {
		t.Fatalf("nothing is due yet: %d %v", n, err)
	}

	exec(`UPDATE yu_review SET scheduled_dt = scheduled_dt - interval '61 minutes' WHERE review_id = $1`, id)
	passed := later.Add(-61 * time.Minute)
	stored := func() (status string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status FROM yu_review WHERE review_id = $1`, id).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	for _, row := range []string{"SCHEDULED", "PUBLISHED"} {
		got := get()
		if stored() != row || got.Status != "PUBLISHED" || !got.PublishedAt.Equal(passed) || !got.ScheduledAt.Equal(passed) || *got.PublishedBy != "SCHEDULE" {
			t.Fatalf("row %s, want %s, reads %+v", stored(), row, got)
		}
		if listed("SCHEDULED") || !listed("PUBLISHED") || !listed("SCHEDULED,PUBLISHED") {
			t.Fatal("a schedule that passed lists under PUBLISHED")
		}
		locked()
		if n, err := repo.PublishDue(ctx); err != nil || (n == 1) != (row == "SCHEDULED") {
			t.Fatalf("the daily write from %s = %d %v", row, n, err)
		}
	}

	call(itPublishOwner, "USER", http.MethodDelete, r+"/published", nil, http.StatusOK)
	if got := get(); got.Status != "SAVED" || got.ScheduledAt != nil || got.PublishedAt != nil || got.PublishedBy != nil {
		t.Fatalf("undone = %+v", got)
	}
	exec(`DELETE FROM yu_review_save_result WHERE review_id = $1 AND result = 'SAVED'`, id)
	call(itPublishOwner, "USER", http.MethodPost, r+"/published", nil, http.StatusOK)
	claimID = first
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("PUBLISHED", nil), http.StatusOK)
	if got := get(); got.Status != "PUBLISHED" || *got.PublishedBy != "MANUAL" || got.PublishUnknownYn != "N" || time.Since(*got.PublishedAt).Abs() > time.Minute {
		t.Fatalf("marked = %+v", got)
	}
	call(itPublishOwner, "USER", http.MethodDelete, r+"/published", nil, http.StatusOK)
	if got := get(); got.Status != "CONFIRMED" {
		t.Fatalf("undone with no save report = %+v", got)
	}
	if n := claims(); n != 1 {
		t.Fatalf("%d claims after the undo", n)
	}
	refused(http.MethodDelete, r+"/published", nil, "REVIEW050")
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("PUBLISHED", nil), http.StatusOK)
	if got := get(); got.Status != "PUBLISHED" || *got.PublishedBy != "APP" || got.PublishUnknownYn != "N" {
		t.Fatalf("published by the app = %+v", got)
	}

	/* A claim that ran out before another app published: its late PUBLISHED is a second post until the owner looks. */
	call(itPublishOwner, "USER", http.MethodDelete, r+"/published", nil, http.StatusOK)
	claims()
	first = claimID
	exec(`UPDATE yu_review_publish_claim SET claim_dt = claim_dt - interval '10 minutes' WHERE claim_id = $1`, first)
	claims()
	call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("PUBLISHED", nil), http.StatusOK)
	claimID = first
	for range 2 {
		call(itPublishOwner, "USER", http.MethodPost, r+"/save-results", report("PUBLISHED", nil), http.StatusOK)
		if got := get(); got.Status != "PUBLISHED" || got.PublishUnknownYn != "Y" {
			t.Fatalf("two posts = %+v", got)
		}
	}
	var twice int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_publish_claim WHERE review_id = $1 AND result = 'PUBLISHED' AND twice_yn = 'Y'
		AND undone_yn = 'N' AND result_dt IS NOT NULL AND modifier = $2`, id, itPublishOwner).Scan(&twice); err != nil || twice != 1 {
		t.Fatalf("the late claim's row: %d, %v", twice, err)
	}
	call(itPublishOwner, "USER", http.MethodPost, r+"/published", nil, http.StatusOK)
	if got := get(); *got.PublishedBy != "APP" || got.PublishUnknownYn != "N" {
		t.Fatalf("the owner has looked = %+v", got)
	}

	/* A claim that runs out unheard and is taken back: closed as the owner's, for good. */
	call(itPublishOwner, "USER", http.MethodDelete, r+"/published", nil, http.StatusOK)
	claims()
	exec(`UPDATE yu_review_publish_claim SET claim_dt = claim_dt - interval '10 minutes' WHERE claim_id = $1`, claimID)
	call(itPublishOwner, "USER", http.MethodDelete, r+"/published", nil, http.StatusOK)
	var result string
	if err := pool.QueryRow(ctx, `SELECT result FROM yu_review_publish_claim WHERE claim_id = $1`, claimID).Scan(&result); err != nil || result != "OWNER" ||
		get().PublishUnknownYn != "N" {
		t.Fatalf("the owner's word = %q, %v, %+v", result, err, get())
	}
	locked()
	call(itPublishOwner, "USER", http.MethodDelete, r, nil, http.StatusOK)
}

/*
TestIntegrationPublishStateMigration migrates to 00024 with a made-up review in every status and
save reports, checks that 00025 keeps them (a PUBLISHED one gets when it last changed and MANUAL),
that down turns a scheduled review into PUBLISHED and the new reports into SAVED without losing a
row, and that up runs again.
*/
func TestIntegrationPublishStateMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_publish_mig")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 24); err != nil {
		t.Fatal(err)
	}
	statuses := []string{"UPLOADED", "DRAFTED", "CONFIRMED", "SAVED", "PUBLISHED"}
	for _, s := range statuses {
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, status, store_name, modify_dt) VALUES ($1, 'u', $1, '지어낸', '2026-05-17 12:00')`, s); err != nil {
			t.Fatal(err)
		}
	}
	for _, res := range []string{"SAVED", "FAILED"} {
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review_save_result (result_id, review_id, draft_version, result, app_version) VALUES ($1, 'SAVED', 1, $1, '0.1.15')`, res); err != nil {
			t.Fatal(err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	bad := func(q string) {
		t.Helper()
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Fatalf("must be rejected: %s", q)
		}
	}
	for round := 1; round <= 2; round++ {
		bad(`UPDATE yu_review SET status = 'SCHEDULED' WHERE review_id = 'SAVED'`)
		if _, err := p.UpTo(ctx, 25); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if count(`SELECT count(*) FROM yu_review WHERE status = review_id AND scheduled_dt IS NULL`) != len(statuses) ||
			count(`SELECT count(*) FROM yu_review WHERE published_dt = '2026-05-17 12:00' AND published_by = 'MANUAL'`) != 1 ||
			count(`SELECT count(*) FROM yu_review WHERE published_dt IS NOT NULL OR published_by IS NOT NULL`) != 1 {
			t.Fatalf("up %d: the reviews must stay as they were", round)
		}
		bad(`UPDATE yu_review SET status = 'SCHEDULED' WHERE review_id = 'SAVED'`)
		bad(`UPDATE yu_review SET status = 'PUBLISHED' WHERE review_id = 'SAVED'`)
		bad(`UPDATE yu_review SET published_by = 'NAVER' WHERE review_id = 'SAVED'`)
		for _, v := range []string{`'A', 'NONE', now(), NULL, NULL, 'N', 'N'`, `'A', 'SAVED', now(), 'SAVED', now(), 'N', 'N'`,
			`'A', 'SAVED', now(), 'FAILED', NULL, 'N', 'N'`, `'A', 'SAVED', now(), NULL, now(), 'N', 'N'`, `'A', 'SAVED', now(), NULL, NULL, 'X', 'N'`,
			`'A', 'SAVED', now(), NULL, NULL, 'Y', 'N'`, `'A', 'SAVED', now(), 'FAILED', now(), 'N', 'Y'`} {
			bad(`INSERT INTO yu_review_publish_claim (claim_id, review_id, claim_dt, result, result_dt, undone_yn, twice_yn) VALUES (` + v + `)`)
		}
		for _, q := range []string{
			`UPDATE yu_review SET status = 'SCHEDULED', scheduled_dt = '2026-05-18 09:00' WHERE review_id = 'SAVED'`,
			`INSERT INTO yu_review_save_result (result_id, review_id, draft_version, result, app_version) VALUES ('NEW', 'SAVED', 1, 'SCHEDULED', '0.2.0')`,
			`INSERT INTO yu_review_publish_claim (claim_id, review_id, claim_dt, result, result_dt, twice_yn) VALUES ('C', 'SAVED', now(), 'SCHEDULED', now(), 'Y')`,
		} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatalf("up %d: %v", round, err)
			}
		}
		if _, err := p.DownTo(ctx, 24); err != nil {
			t.Fatalf("00025 must go down cleanly: %v", err)
		}
		if count(`SELECT count(*) FROM yu_review`) != len(statuses) || count(`SELECT count(*) FROM yu_review WHERE review_id = 'SAVED' AND status = 'PUBLISHED'`) != 1 ||
			count(`SELECT count(*) FROM yu_review_save_result WHERE result = 'SAVED'`) != 2 || count(`SELECT count(*) FROM yu_review_save_result`) != 3 {
			t.Fatalf("down %d: a scheduled review becomes PUBLISHED and no row goes", round)
		}
		for _, q := range []string{`UPDATE yu_review SET status = 'SAVED' WHERE review_id = 'SAVED'`, `DELETE FROM yu_review_save_result WHERE result_id = 'NEW'`} {
			if _, err := pool.Exec(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
}
