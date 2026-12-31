package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/post"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* isCode reports whether err is the API error with that code. */
func isCode(err error, code string) bool {
	re, ok := errors.AsType[*response.Error](err)
	return ok && re.Code == code
}

/* reviewRows counts what the review has left in each of its tables. */
func reviewRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id string) int {
	t.Helper()
	n := 0
	for _, table := range []string{"yu_review", "yu_review_photo", "yu_review_draft", "yu_review_save_result", "yu_review_publish_claim"} {
		var c int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE review_id = $1`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		n += c
	}
	return n
}

/*
TestIntegrationReviewDelete deletes made-up reviews from a real Postgres and a local bucket: every
status goes with its photos, drafts and save results, the Claude call log stays, a drafting review
is 409 REVIEW017, someone else's 404 REVIEW009, and the bucket prefix keeps a neighbour whose id
starts the same. No Claude call. The name starts with TestIntegration so verify:e2e picks it up.
*/
func TestIntegrationReviewDelete(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_reviewdelete_it")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	files := objectstore.NewLocal(t.TempDir())
	svc := reviews.NewService(ctx, repo, files, nil, nil, "/api/v1/yuunnmy/review", reviews.DraftSettings{},
		func(int, post.Post) string { return "" })
	const owner = "user-test"
	me, stranger := reviews.Actor{ID: owner}, reviews.Actor{ID: "user-stranger"}
	if _, err := pool.Exec(ctx, `INSERT INTO yu_llm_call (call_id, feature, backend, model, status, created_at)
		VALUES ('01JITDELETECALL00000000001', 'review-draft', 'API', 'model-test', 'DONE', now())`); err != nil {
		t.Fatal(err)
	}
	doc := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}
	seed := func(id, status string) {
		t.Helper()
		if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
			StoreName: "지어낸 국수", SponsoredYn: "N"}, nil, "it"); err != nil {
			t.Fatal(err)
		}
		key := reviews.Prefix(id) + "01JITPHOTO" + id[len(id)-16:]
		if err := repo.AddPhotos(ctx, id, []reviews.Photo{{PhotoID: "01JITPHOTO" + id[len(id)-16:], ObjectKey: key, OriginalName: "front.jpg",
			ContentType: "image/jpeg", Size: 3}}, 10, "it"); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{key, reviews.SizeKey(key, "thumb"), reviews.FailedUsageKey(id)} {
			if err := files.Put(ctx, k, "image/jpeg", []byte{1, 2, 3}); err != nil {
				t.Fatal(err)
			}
		}
		if status == reviews.StatusUploaded {
			return
		}
		if _, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: "지어낸 초안", Blocks: doc, Report: &compose.Report{}}, "it"); err != nil {
			t.Fatal(err)
		}
		if status == reviews.StatusDrafted {
			return
		}
		if err := repo.ConfirmDraft(ctx, id, 1, "it"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review_save_result (result_id, review_id, draft_version, result, app_version)
			VALUES ($1, $2, 1, 'SAVED', '0.0.1')`, "01JITSAVE"+id[len(id)-17:], id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review_publish_claim (claim_id, review_id, claim_dt) VALUES ($1, $2, now())`,
			"01JITCLAIM"+id[len(id)-16:], id); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review SET status = $2, scheduled_dt = now(), published_dt = now(), published_by = 'APP'
			WHERE review_id = $1`, id, status); err != nil {
			t.Fatal(err)
		}
	}
	for i, status := range []string{reviews.StatusUploaded, reviews.StatusDrafted, reviews.StatusConfirmed, reviews.StatusSaved,
		reviews.StatusScheduled, reviews.StatusPublished} {
		id := "01JITDELETESTATUS00000000" + string(rune('1'+i))
		seed(id, status)
		if _, err := svc.DeleteReview(ctx, stranger, id); !isCode(err, "REVIEW009") {
			t.Fatalf("%s: a stranger must get 404, got %v", status, err)
		}
		out, err := svc.DeleteReview(ctx, me, id)
		if err != nil || out.FilesRemovedYn != "Y" || out.Warning != nil {
			t.Fatalf("%s: delete = %+v, %v", status, out, err)
		}
		if n := reviewRows(t, ctx, pool, id); n != 0 {
			t.Fatalf("%s: %d rows left", status, n)
		}
		if _, err := files.Get(ctx, reviews.FailedUsageKey(id)); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s: the folder must be gone: %v", status, err)
		}
	}
	var calls int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_llm_call`).Scan(&calls); err != nil || calls != 1 {
		t.Fatalf("the Claude call log must stay: %d, %v", calls, err)
	}

	const base, near = "01JITDELETEPREFIX000000001", "01JITDELETEPREFIX000000001X"
	seed(base, reviews.StatusDrafted)
	if err := files.Put(ctx, "reviews/"+near+"/keep.jpg", "image/jpeg", []byte{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'Y' WHERE review_id = $1`, base); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteReview(ctx, me, base); !isCode(err, "REVIEW017") {
		t.Fatalf("a drafting review must be 409 REVIEW017, got %v", err)
	}
	if n := reviewRows(t, ctx, pool, base); n == 0 {
		t.Fatal("a refused delete must leave the rows")
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'N' WHERE review_id = $1`, base); err != nil {
		t.Fatal(err)
	}
	if out, err := svc.DeleteReview(ctx, me, base); err != nil || out.FilesRemovedYn != "Y" {
		t.Fatalf("delete = %+v, %v", out, err)
	}
	if _, err := files.Get(ctx, "reviews/"+near+"/keep.jpg"); err != nil {
		t.Fatalf("a neighbour folder must stay: %v", err)
	}
	if _, err := svc.Get(ctx, me, base); !isCode(err, "REVIEW009") {
		t.Fatalf("a deleted review must be 404, got %v", err)
	}
}

/*
TestIntegrationDraftDelete deletes made-up draft versions from a real Postgres: a deleted middle
version leaves every read the screens make (list, one version, latestDraftVersion, latestDraftAt)
but keeps its ownerFeedback for the chain and its number, a confirmed version is 409 REVIEW012, a
drafting review 409 REVIEW017, and deleting the last version moves the review back to UPLOADED so a
new draft can be saved.
*/
func TestIntegrationDraftDelete(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_draftdelete_it")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := reviews.NewRepository(pool)
	const id, owner = "01JITDRAFTDELETE0000000001", "user-test"
	if _, err := repo.CreateReview(ctx, reviews.Review{ReviewID: id, OwnerUserID: owner, Status: reviews.StatusUploaded,
		StoreName: "지어낸 국수", SponsoredYn: "N"}, nil, "it"); err != nil {
		t.Fatal(err)
	}
	doc := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 본문</p>"}}
	save := func(title string, of *compose.OwnerFeedback) int {
		t.Helper()
		v, err := repo.SaveDraft(ctx, reviews.Draft{ReviewID: id, Title: title, Blocks: doc,
			Report: &compose.Report{OwnerFeedback: of, Rounds: 1}}, "it")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	save("첫 초안", nil)
	save("둘째", &compose.OwnerFeedback{FromVersion: 1, Feedback: "지어낸 첫 의견", MenuBoardExclude: []string{"지어낸 메뉴"}})
	v3 := save("셋째", &compose.OwnerFeedback{FromVersion: 2, Feedback: "지어낸 둘째 의견"})
	if err := repo.DeleteDraft(ctx, id, 2, "it"); err != nil {
		t.Fatal(err)
	}
	if d, err := repo.Draft(ctx, id, 2); err != nil || d != nil {
		t.Fatalf("a deleted version must not be read: %+v, %v", d, err)
	}
	chain, err := repo.ChainDraft(ctx, id, 2)
	if err != nil || chain == nil || chain.Title != "" || len(chain.Blocks) != 0 || chain.Report.OwnerFeedback == nil ||
		chain.Report.OwnerFeedback.FromVersion != 1 || chain.Report.OwnerFeedback.Feedback != "지어낸 첫 의견" ||
		len(chain.Report.OwnerFeedback.MenuBoardExclude) != 1 || chain.Report.Rounds != 0 {
		t.Fatalf("the chain keeps only ownerFeedback: %+v, %v", chain, err)
	}
	list, err := repo.Drafts(ctx, id)
	if err != nil || len(list) != 2 || list[0].Version != 3 || list[1].Version != 1 {
		t.Fatalf("drafts = %+v, %v", list, err)
	}
	if err := repo.DeleteDraft(ctx, id, 2, "it"); !isCode(err, "REVIEW011") {
		t.Fatalf("deleting twice must be 404 REVIEW011, got %v", err)
	}
	if err := repo.UpdateDraft(ctx, reviews.Draft{ReviewID: id, Version: 2, Title: "되살림", Blocks: doc, Report: &compose.Report{}}, "it"); !isCode(err, "REVIEW011") {
		t.Fatalf("a deleted version must not be edited, got %v", err)
	}
	if err := repo.ConfirmDraft(ctx, id, 2, "it"); !isCode(err, "REVIEW011") {
		t.Fatalf("a deleted version must not be confirmed, got %v", err)
	}
	if err := repo.DeleteDraft(ctx, id, 9, "it"); !isCode(err, "REVIEW011") {
		t.Fatalf("a missing version must be 404 REVIEW011, got %v", err)
	}
	if v := save("넷째", &compose.OwnerFeedback{FromVersion: v3, Feedback: "지어낸 셋째 의견"}); v != 4 {
		t.Fatalf("the next number must skip the deleted one: %d", v)
	}

	if err := repo.DeleteDraft(ctx, id, 4, "it"); err != nil {
		t.Fatal(err)
	}
	r, err := repo.Review(ctx, id)
	if err != nil || r.LatestDraft == nil || *r.LatestDraft != 3 || r.LatestDraftAt == nil || r.Status != reviews.StatusDrafted {
		t.Fatalf("latest after deleting v4 = %+v, %v", r, err)
	}
	all, _ := repo.Reviews(ctx, owner, nil)
	if len(all) != 1 || all[0].LatestDraft == nil || *all[0].LatestDraft != 3 {
		t.Fatalf("the list must agree: %+v", all)
	}

	if _, err := pool.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'Y' WHERE review_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteDraft(ctx, id, 3, "it"); !isCode(err, "REVIEW017") {
		t.Fatalf("a drafting review must be 409 REVIEW017, got %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review SET drafting_yn = 'N' WHERE review_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{3, 1} {
		if err := repo.DeleteDraft(ctx, id, v, "it"); err != nil {
			t.Fatalf("delete v%d: %v", v, err)
		}
	}
	if r, _ := repo.Review(ctx, id); r.Status != reviews.StatusUploaded || r.LatestDraft != nil || r.LatestDraftAt != nil {
		t.Fatalf("no version left must be UPLOADED: %+v", r)
	}
	if v := save("새 첫 초안", nil); v != 5 {
		t.Fatalf("a new draft after the last was deleted = %d", v)
	}
	if r, _ := repo.Review(ctx, id); r.Status != reviews.StatusDrafted {
		t.Fatalf("a new draft must make it DRAFTED: %+v", r)
	}
	if err := repo.ConfirmDraft(ctx, id, 5, "it"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteDraft(ctx, id, 5, "it"); !isCode(err, "REVIEW012") {
		t.Fatalf("a confirmed review's version must be 409 REVIEW012, got %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET deleted_yn = 'Y' WHERE review_id = $1 AND version = 5`, id); err == nil {
		t.Fatal("a CONFIRMED version must never be marked deleted")
	}
}

/*
TestIntegrationDraftDeleteMigration migrates to 00016 with a draft in it, checks that 00017 adds
deleted_yn as N with its Y/N CHECK, that down drops it (and the rows already deleted), and that up
runs again.
*/
func TestIntegrationDraftDeleteMigration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_draft_deleted")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	const id = "01JITDRAFTDELETEDMIGRATE01"
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review (review_id, owner_user_id, store_name) VALUES ($1, 'u', '지어낸')`, id); err != nil {
		t.Fatal(err)
	}
	insert := func(draftID string, version int) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO yu_review_draft (draft_id, review_id, version, title, blocks, editor_report, style_guide_version)
			VALUES ($1, $2, $3, '지어낸', '[]', '{}', 1)`, draftID, id, version); err != nil {
			t.Fatal(err)
		}
	}
	insert("01JITDRAFTDELETEDMIGRATE11", 1)
	columns := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name = 'yu_review_draft' AND column_name = 'deleted_yn'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for round := 1; round <= 2; round++ {
		if _, err := p.UpTo(ctx, 17); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if columns() != 1 {
			t.Fatalf("up %d: no deleted_yn", round)
		}
		var yn string
		if err := pool.QueryRow(ctx, `SELECT deleted_yn FROM yu_review_draft WHERE review_id = $1 AND version = 1`, id).Scan(&yn); err != nil || yn != "N" {
			t.Fatalf("up %d: an old draft is not deleted: %q %v", round, yn, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET deleted_yn = 'X' WHERE review_id = $1`, id); err == nil {
			t.Fatalf("up %d: deleted_yn must be Y or N", round)
		}
		insert("01JITDRAFTDELETEDMIGRATE12", 2)
		if _, err := pool.Exec(ctx, `UPDATE yu_review_draft SET deleted_yn = 'Y' WHERE review_id = $1 AND version = 2`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := p.DownTo(ctx, 16); err != nil {
			t.Fatalf("00017 must go down cleanly: %v", err)
		}
		if columns() != 0 {
			t.Fatalf("down %d: deleted_yn is still there", round)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_draft WHERE review_id = $1`, id).Scan(&n); err != nil || n != 1 {
			t.Fatalf("down %d: only the deleted version goes: %d, %v", round, n, err)
		}
	}
}

/*
reviewDeleteFlow is the smoke of the delete routes through the HTTP layer: a member makes a review,
someone else's DELETE is 404 REVIEW009, a version that is not there 404 REVIEW011, the owner's
DELETE answers filesRemovedYn Y, and the review is 404 after. Both DELETE routes sit under the
reviews/** SERVICE_MEMBER policy and RequireMember: a non-member is 403 COMMON109.
*/
func reviewDeleteFlow(t *testing.T, call userCall, owner, stranger string) {
	t.Helper()
	var made struct {
		Data itReview `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodPost, "/review/reviews", map[string]any{"storeName": "지어낸 국수",
		"points": []string{"지어낸 포인트"}, "menus": itMenus, "conceptId": itSeedConcept}, http.StatusCreated), &made)
	r := "/review/reviews/" + made.Data.ReviewID
	const outsider = "01JITOUTSIDER0000000000000"
	if !strings.Contains(call(outsider, "USER", http.MethodDelete, r, nil, http.StatusForbidden), "COMMON109") {
		t.Fatal("a non-member must get COMMON109 on DELETE")
	}
	if !strings.Contains(call(outsider, "USER", http.MethodDelete, r+"/drafts/1", nil, http.StatusForbidden), "COMMON109") {
		t.Fatal("a non-member must get COMMON109 on a draft DELETE")
	}
	if !strings.Contains(call(stranger, "USER", http.MethodDelete, r, nil, http.StatusNotFound), "REVIEW009") {
		t.Fatal("someone else's review must be 404 REVIEW009")
	}
	if !strings.Contains(call(owner, "USER", http.MethodDelete, r+"/drafts/1", nil, http.StatusNotFound), "REVIEW011") {
		t.Fatal("a version that is not there must be 404 REVIEW011")
	}
	var gone struct {
		Data reviews.Removed `json:"data"`
	}
	decode(t, call(owner, "USER", http.MethodDelete, r, nil, http.StatusOK), &gone)
	if gone.Data.ReviewID != made.Data.ReviewID || gone.Data.FilesRemovedYn != "Y" || gone.Data.Warning != nil {
		t.Fatalf("delete = %+v", gone.Data)
	}
	call(owner, "USER", http.MethodGet, r, nil, http.StatusNotFound)
	call(owner, "USER", http.MethodDelete, r, nil, http.StatusNotFound)
}
