package app

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/so01057/Zemnnni-MyWorld/go-common/membership"
	"github.com/so01057/Zemnnni-MyWorld/go-common/withdrawal"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/cleanup"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/compose"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

/* Made-up users. The ids differ in the last letter only, so a match that is not exact would show. */
const (
	itLeaving = "01jitleavinguser0000000001"
	itStaying = "01jitleavinguser0000000002"
)

/* itStoreName and itDraftText are what a log must never carry. */
const (
	itStoreName = "지어낸 탈퇴 국숫집"
	itDraftText = "지어낸 탈퇴 본문"
)

/* userTables are the tables with a row per user, and the column that names the user. */
var userTables = map[string]string{
	"yu_service_member": "user_id",
	"yu_access_request": "user_id",
	"yu_review":         "owner_user_id",
	"yu_notify_outbox":  "user_id",
}

/* sharedTables belong to no user: a withdrawal must leave every row. */
var sharedTables = []string{"yu_llm_call", "yu_review_post", "yu_review_collect_run", "yu_review_style_guide",
	"yu_review_style_guide_run", "yu_review_concept", "yu_review_sponsor_template", "yu_review_desktop_release", "yu_grade_master",
	"yu_access_policy"}

/* failOn is a bucket whose folder removal fails for one review after taking one file away, as a bucket that stops halfway does. */
type failOn struct {
	objectstore.Store
	reviewID string
	first    string
	calls    int
}

func (b *failOn) DeletePrefix(ctx context.Context, prefix string) error {
	if b.reviewID == "" || prefix != reviews.Prefix(b.reviewID) {
		return b.Store.DeletePrefix(ctx, prefix)
	}
	b.calls++
	if err := b.Store.Delete(ctx, b.first); err != nil {
		return err
	}
	return errors.New("made-up bucket failure")
}

/* withdrawalWorld is two users' made-up data on a real Postgres and a local bucket. */
type withdrawalWorld struct {
	t     *testing.T
	ctx   context.Context
	pool  *pgxpool.Pool
	repo  *reviews.Repository
	files objectstore.Store
}

func (w withdrawalWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(w.ctx, sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w withdrawalWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.pool.QueryRow(w.ctx, sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

/* keys are the bucket objects of the review: the photo, a smaller size of it and a failed run's usage. */
func reviewKeys(id string) []string {
	photo := reviews.Prefix(id) + "P" + id[1:]
	return []string{photo, reviews.SizeKey(photo, "thumb"), reviews.FailedUsageKey(id)}
}

/* review adds a review of user with a photo, its bucket objects, a draft (which writes a notification) and a save result. */
func (w withdrawalWorld) review(id, user string) {
	w.t.Helper()
	if _, err := w.repo.CreateReview(w.ctx, reviews.Review{ReviewID: id, OwnerUserID: user, Status: reviews.StatusUploaded,
		StoreName: itStoreName, SponsoredYn: "N"}, nil, user); err != nil {
		w.t.Fatal(err)
	}
	keys := reviewKeys(id)
	if err := w.repo.AddPhotos(w.ctx, id, []reviews.Photo{{PhotoID: "P" + id[1:], ObjectKey: keys[0],
		OriginalName: "front.jpg", ContentType: "image/jpeg", Size: 3}}, 10, user); err != nil {
		w.t.Fatal(err)
	}
	for _, k := range keys {
		if err := w.files.Put(w.ctx, k, "image/jpeg", []byte{1, 2, 3}); err != nil {
			w.t.Fatal(err)
		}
	}
	if _, err := w.repo.SaveDraft(w.ctx, reviews.Draft{ReviewID: id, Title: "지어낸 탈퇴 초안",
		Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>" + itDraftText + "</p>"}}, Report: &compose.Report{}}, "it"); err != nil {
		w.t.Fatal(err)
	}
	w.exec(`INSERT INTO yu_review_save_result (result_id, review_id, draft_version, result, app_version)
		VALUES ($1, $2, 1, 'SAVED', '0.0.1')`, "S"+id[1:], id)
}

/* user makes user a member with an approved request. */
func (w withdrawalWorld) user(id string) {
	w.t.Helper()
	w.exec(`INSERT INTO yu_service_member (user_id, status, grade, join_dt) VALUES ($1, 'Y', 'MEMBER', now())`, id)
	w.exec(`INSERT INTO yu_access_request (request_id, user_id, note, status) VALUES ($1, $2, '지어낸 신청', 'APPROVED')`,
		"R"+id[1:], id)
}

/* rowsOf counts the user's rows: one number per user table, then the rows under their reviews. */
func (w withdrawalWorld) rowsOf(user string, reviewIDs ...string) map[string]int {
	w.t.Helper()
	out := map[string]int{}
	for table, column := range userTables {
		out[table] = w.count(`SELECT count(*) FROM `+table+` WHERE `+column+` = $1`, user)
	}
	for _, table := range []string{"yu_review_photo", "yu_review_draft", "yu_review_save_result"} {
		out[table] = w.count(`SELECT count(*) FROM `+table+` WHERE review_id = ANY($1)`, reviewIDs)
	}
	return out
}

/* objects counts which of the reviews' bucket objects are there. */
func (w withdrawalWorld) objects(reviewIDs ...string) int {
	w.t.Helper()
	n := 0
	for _, id := range reviewIDs {
		for _, k := range reviewKeys(id) {
			_, err := w.files.Get(w.ctx, k)
			if err == nil {
				n++
			} else if !errors.Is(err, objectstore.ErrNotFound) {
				w.t.Fatal(err)
			}
		}
	}
	return n
}

func (w withdrawalWorld) shared() map[string]int {
	w.t.Helper()
	out := map[string]int{}
	for _, table := range sharedTables {
		out[table] = w.count(`SELECT count(*) FROM ` + table)
	}
	return out
}

func sameCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

/* seedWithdrawal fills the world: both users with two reviews each, and rows in the tables that belong to no user. */
func seedWithdrawal(w withdrawalWorld, leaving, staying []string) {
	w.t.Helper()
	for _, u := range []string{itLeaving, itStaying} {
		w.user(u)
	}
	for _, id := range leaving {
		w.review(id, itLeaving)
	}
	for _, id := range staying {
		w.review(id, itStaying)
	}
	w.exec(`INSERT INTO yu_llm_call (call_id, feature, backend, model, status, created_at)
		VALUES ('01JITWCALL0000000000000001', 'review-draft', 'API', 'model-test', 'DONE', now())`)
	w.exec(`INSERT INTO yu_review_post (post_id, log_no, title, editor, blocks, collected_at)
		VALUES ('01JITWPOST0000000000000001', '900001', '지어낸 글', 'SMARTEDITOR_ONE', '[]', now())`)
	w.exec(`INSERT INTO yu_review_style_guide (guide_id, version, status, content, batch_summaries, stats, based_on_post_count, post_filter, creator)
		VALUES ('01JITWGUIDE000000000000001', 1, 'APPROVED', '지어낸 가이드', '[]', '{}', 1, '{}', $1)`, itLeaving)
	w.exec(`INSERT INTO yu_review_sponsor_template (template_id, name, html, creator)
		VALUES ('01JITWTEMPLATE000000000001', '지어낸 템플릿', '<p>지어낸 코드</p>', $1)`, itLeaving)
	w.exec(`INSERT INTO yu_review_desktop_release (release_id, version, file_name, object_key, byte_size, sha256, creator)
		VALUES ('01JITWRELEASE0000000000001', '9.9.9', 'autopost-9.9.9-win64.zip', 'desktop/autopost/9.9.9/autopost-9.9.9-win64.zip', 3, $1, $2)`,
		strings.Repeat("a", 64), itLeaving)
	if err := w.files.Put(w.ctx, "desktop/autopost/9.9.9/autopost-9.9.9-win64.zip", "application/zip", []byte{1, 2, 3}); err != nil {
		w.t.Fatal(err)
	}
}

/*
TestIntegrationWithdrawalCleanup removes a made-up withdrawn user on a real Postgres and a local
bucket: only that user's rows and bucket folders go, a second user (whose id differs in one letter) and
the tables that belong to no user stay, a bucket that fails halfway leaves the rest for the next
call, a second call changes nothing, a review whose draft was being made goes and its generation
then brings nothing back, a value that is not a user id (an id in upper or mixed case too) removes
nothing and is no error, and the
log has the user id and counts but no store name or text. No Claude call, no Redis.
*/
func TestIntegrationWithdrawalCleanup(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_withdrawal_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	bucket := &failOn{Store: objectstore.NewLocal(t.TempDir())}
	w := withdrawalWorld{t: t, ctx: ctx, pool: pool, repo: reviews.NewRepository(pool).Notifying(true), files: bucket.Store}
	leaving := []string{"01JITWLEAVE000000000000001", "01JITWLEAVE000000000000002"}
	staying := []string{"01JITWSTAY0000000000000001", "01JITWSTAY0000000000000002"}
	seedWithdrawal(w, leaving, staying)
	drafting := leaving[1]
	if err := w.repo.StartDrafting(ctx, drafting, itLeaving); err != nil {
		t.Fatal(err)
	}
	stayRows, stayObjects, shared := w.rowsOf(itStaying, staying...), w.objects(staying...), w.shared()
	if got := w.rowsOf(itLeaving, leaving...); got["yu_review"] != 2 || got["yu_review_photo"] != 2 || got["yu_review_draft"] != 2 ||
		got["yu_review_save_result"] != 2 || got["yu_notify_outbox"] != 2 || got["yu_service_member"] != 1 || got["yu_access_request"] != 1 {
		t.Fatalf("seed = %+v", got)
	}
	untouched := func(when string) {
		t.Helper()
		if got := w.rowsOf(itStaying, staying...); !sameCounts(got, stayRows) {
			t.Fatalf("%s: the other user's rows changed: %+v, were %+v", when, got, stayRows)
		}
		if got := w.objects(staying...); got != stayObjects {
			t.Fatalf("%s: the other user's bucket objects changed: %d, were %d", when, got, stayObjects)
		}
		if got := w.shared(); !sameCounts(got, shared) {
			t.Fatalf("%s: tables that belong to no user changed: %+v, were %+v", when, got, shared)
		}
		if _, err := w.files.Get(ctx, "desktop/autopost/9.9.9/autopost-9.9.9-win64.zip"); err != nil {
			t.Fatalf("%s: the desktop release file must stay: %v", when, err)
		}
	}
	logs := captureLogs(t)
	svc := cleanup.NewService(pool, bucket)

	/* A user with nothing here: a success that removes nothing. */
	if err := svc.RemoveUser(ctx, "01jitnobody000000000000001"); err != nil {
		t.Fatalf("nobody: %v", err)
	}
	untouched("nobody")
	if got := w.rowsOf(itLeaving, leaving...); total(got) != 12 {
		t.Fatalf("nobody: the leaving user's rows changed: %+v", got)
	}

	/* Not a user id: a success that removes nothing, so the message is acknowledged, and a log with the length only. */
	notIDs := []string{"", " ", itStaying[:25], itStaying + "1", itStaying[:25] + "%", strings.Repeat("_", 26), " " + itStaying[:25],
		itStaying[:25] + "\n", "bad\x00user", "\xff\xfe", "'; DROP TABLE yu_review; --", "한글" + itStaying[:24], strings.Repeat("a", 5000),
		strings.ToUpper(itLeaving), strings.ToUpper(itStaying), "01JIT" + itLeaving[5:], itLeaving[:25] + "A"}
	for _, bad := range notIDs {
		if err := svc.RemoveUser(ctx, bad); err != nil {
			t.Fatalf("not a user id (%d bytes) must be no error: %v", len(bad), err)
		}
	}
	untouched("not a user id")
	if got := w.rowsOf(itLeaving, leaving...); total(got) != 12 {
		t.Fatalf("not a user id: the leaving user's rows changed: %+v", got)
	}
	if got := logs(); strings.Count(got, "userId 모양이 아닌 탈퇴 이벤트") != len(notIDs) || strings.Count(got, `"level":"WARN"`) != len(notIDs) ||
		strings.Contains(got, `"level":"ERROR"`) || !containsOnce(got, `"length":5000`) || strings.Contains(got, "DROP TABLE") ||
		strings.Contains(got, itStaying[:25]) || strings.Contains(got, "aaaaaaaa") || strings.Contains(got, "01JIT") {
		t.Fatalf("not a user id must warn once each with the length only: %.2000s", got)
	}

	/* The bucket fails on the second review: an error, the first review is gone, the second keeps its rows and so its folder's name. */
	bucket.reviewID, bucket.first = drafting, reviewKeys(drafting)[0]
	if err := svc.RemoveUser(ctx, itLeaving); err == nil {
		t.Fatal("a bucket failure must be an error, so the message is not acknowledged")
	}
	if got := w.rowsOf(itLeaving, leaving[0]); got["yu_review"] != 1 || got["yu_review_photo"] != 0 || got["yu_review_draft"] != 0 ||
		got["yu_review_save_result"] != 0 {
		t.Fatalf("halfway: the first review must be gone and the second kept: %+v", got)
	}
	if got := w.rowsOf(itLeaving, drafting); got["yu_review_photo"] != 1 || got["yu_review_draft"] != 1 || got["yu_review_save_result"] != 1 {
		t.Fatalf("halfway: the review whose folder is not cleared must keep its rows: %+v", got)
	}
	if w.objects(leaving[0]) != 0 || w.objects(drafting) != 2 || bucket.calls != 1 {
		t.Fatalf("halfway: objects = %d and %d after %d failing calls", w.objects(leaving[0]), w.objects(drafting), bucket.calls)
	}
	untouched("halfway")

	/* The bucket works again: the next call goes on and ends. */
	bucket.reviewID = ""
	if err := svc.RemoveUser(ctx, itLeaving); err != nil {
		t.Fatalf("retry: %v", err)
	}
	gone := func(when string) {
		t.Helper()
		if got := w.rowsOf(itLeaving, leaving...); total(got) != 0 {
			t.Fatalf("%s: rows left: %+v", when, got)
		}
		if got := w.objects(leaving...); got != 0 {
			t.Fatalf("%s: %d bucket objects left", when, got)
		}
		untouched(when)
	}
	gone("retry")

	/* The generation that was running ends after the removal, saved or failed: nothing comes back and nothing breaks. */
	if _, err := w.repo.SaveDraft(ctx, reviews.Draft{ReviewID: drafting, Title: "늦은 초안",
		Blocks: []blocks.Block{{Type: blocks.TypeText, HTML: "<p>늦은 본문</p>"}}, Report: &compose.Report{}}, "it"); !isCode(err, "REVIEW009") {
		t.Fatalf("a draft of a removed review must be refused as REVIEW009, got %v", err)
	}
	message := "지어낸 실패"
	for _, msg := range []*string{nil, &message} {
		if err := w.repo.FinishDrafting(ctx, drafting, msg); err != nil {
			t.Fatalf("finishing a removed review must not fail: %v", err)
		}
	}
	if n, err := w.repo.FailInterrupted(ctx, time.Now()); err != nil || n != 0 {
		t.Fatalf("interrupted = %d, %v", n, err)
	}
	gone("late generation")

	/* A second call: the same result. */
	if err := svc.RemoveUser(ctx, itLeaving); err != nil {
		t.Fatalf("twice: %v", err)
	}
	gone("twice")

	got := logs()
	mustNotLeak(t, "log", got, itStoreName, itDraftText, "지어낸 탈퇴 초안", "지어낸 신청")
	if strings.Count(got, "탈퇴 회원 데이터 삭제") != 3 || !containsOnce(got, "다 지우지 못함") || !strings.Contains(got, `"userId":"`+itLeaving+`"`) ||
		!strings.Contains(got, `"reviews":1,"photos":1,"drafts":1,"saveResults":1,"notifications":2`) {
		t.Fatalf("log must name the user and the counts: %s", got)
	}
}

/*
TestIntegrationWithdrawalLateReview shows the one way a review outlives its owner's withdrawal. The
membership check is not cached (the guard's 30 seconds are for the policy rows): right after the
cleanup the user is no member, so a new request is refused. But a create request that passed the
check before the cleanup and writes its row after the cleanup's last look for reviews leaves that
row, since CreateReview does not look at the membership again. A second withdrawal event would
remove it; auth sends one.
*/
func TestIntegrationWithdrawalLateReview(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_withdrawal_late_it")
	if on, err := Prepare(ctx, pool, true); err != nil || !on {
		t.Fatalf("migrate: %v, %v", on, err)
	}
	files := objectstore.NewLocal(t.TempDir())
	w := withdrawalWorld{t: t, ctx: ctx, pool: pool, repo: reviews.NewRepository(pool).Notifying(true), files: files}
	w.user(itLeaving)
	w.review("01JITWLEAVE000000000000001", itLeaving)
	guard, err := membership.New(pool, Tables, membership.Authenticated, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	member := func(when string, want bool) {
		t.Helper()
		if got, err := guard.IsMember(ctx, itLeaving); err != nil || got != want {
			t.Fatalf("%s: member = %v, %v, want %v", when, got, err, want)
		}
	}
	reviewsLeft := func() int { return w.count(`SELECT count(*) FROM yu_review WHERE owner_user_id = $1`, itLeaving) }
	svc := cleanup.NewService(pool, files)

	/* The late request passes the membership check here, before the cleanup. */
	member("before", true)
	if err := svc.RemoveUser(ctx, itLeaving); err != nil {
		t.Fatal(err)
	}
	/* No 30 second window: a request that starts now is refused (403 COMMON109). */
	member("right after the cleanup", false)
	if got := reviewsLeft(); got != 0 {
		t.Fatalf("%d reviews left after the cleanup", got)
	}
	/* The late request writes its row now, after the cleanup's last look. */
	if _, err := w.repo.CreateReview(ctx, reviews.Review{ReviewID: "01JITWLATE0000000000000001", OwnerUserID: itLeaving,
		Status: reviews.StatusUploaded, StoreName: itStoreName, SponsoredYn: "N"}, nil, itLeaving); err != nil {
		t.Fatal(err)
	}
	if got := reviewsLeft(); got != 1 {
		t.Fatalf("the late review must be left (the known gap): %d", got)
	}
	member("after the late review", false)
	/* Only another event for the same user takes it away. */
	if err := svc.RemoveUser(ctx, itLeaving); err != nil {
		t.Fatal(err)
	}
	if got := reviewsLeft(); got != 0 {
		t.Fatalf("%d reviews left after a second cleanup", got)
	}
}

/* Without REDIS_HOST the withdrawal consumer does not start and warns once; it needs no notification setting. */
func TestConsumeWithdrawalsNeedsRedis(t *testing.T) {
	logs := captureLogs(t)
	if (Service{}).ConsumeWithdrawals(context.Background(), platform.Config{Notify: platform.NotifyConfig{Enabled: true}}) {
		t.Fatal("no REDIS_HOST: the consumer must not start")
	}
	if got := logs(); !containsOnce(got, `"level":"WARN"`) || !containsOnce(got, "탈퇴 이벤트를 읽지 않는다") {
		t.Fatalf("no REDIS_HOST must warn once: %s", got)
	}
}

/* itWithdrawalRedisDB keeps the test's stream apart from a running local stack, which reads database 0. */
const itWithdrawalRedisDB = 13

/*
TestIntegrationWithdrawalStream puts a withdrawal event on a real Redis stream and reads it with
the group and consumer name the service uses: the named user's data goes, the other user's stays,
and every message is acknowledged, the ones that are not a user id (the other user's id in upper and
mixed case among them) too. It also needs YUUNNMY_IT_REDIS_ADDR (host:port of a throwaway
Redis without a password); without it the test is skipped.
*/
func TestIntegrationWithdrawalStream(t *testing.T) {
	adminURL := itAdminURL(t)
	addr := os.Getenv("YUUNNMY_IT_REDIS_ADDR")
	if addr == "" {
		t.Skip("YUUNNMY_IT_REDIS_ADDR not set")
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: itWithdrawalRedisDB})
	t.Cleanup(func() {
		_ = rdb.Del(context.Background(), withdrawal.Stream).Err()
		_ = rdb.Close()
	})
	if err := rdb.Del(ctx, withdrawal.Stream).Err(); err != nil {
		t.Fatal(err)
	}
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_withdrawal_stream_it")
	if _, err := Prepare(ctx, pool, true); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	files := objectstore.NewLocal(t.TempDir())
	w := withdrawalWorld{t: t, ctx: ctx, pool: pool, repo: reviews.NewRepository(pool).Notifying(true), files: files}
	leaving, staying := []string{"01JITWLEAVE000000000000001"}, []string{"01JITWSTAY0000000000000001"}
	seedWithdrawal(w, leaving, staying)
	stayRows, shared := w.rowsOf(itStaying, staying...), w.shared()

	/*
		Values that are not a user id come first, the staying user's id in upper and mixed case among them: they
		must be acknowledged too, not read again every round, and remove nothing.
	*/
	for _, id := range []string{"bad\x00user", strings.ToUpper(itStaying), "01JIT" + itStaying[5:], strings.ToUpper(itLeaving), itLeaving} {
		if err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: withdrawal.Stream, Values: map[string]any{withdrawal.FieldUserID: id}}).Err(); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		withdrawal.Consume(ctx, rdb, withdrawalGroup, withdrawalConsumer, 50*time.Millisecond, cleanup.NewService(pool, files).RemoveUser)
	}()
	deadline := time.Now().Add(20 * time.Second)
	for {
		pending, err := rdb.XPending(ctx, withdrawal.Stream, withdrawalGroup).Result()
		if err == nil && pending.Count == 0 && total(w.rowsOf(itLeaving, leaving...)) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the withdrawal was not handled in time: rows %+v, pending %+v, %v", w.rowsOf(itLeaving, leaving...), pending, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stop()
	<-done
	/* The consumer's context is over; the checks below read with their own. */
	w.ctx = context.Background()
	if got := w.objects(leaving...); got != 0 {
		t.Fatalf("%d bucket objects left", got)
	}
	if got := w.rowsOf(itStaying, staying...); !sameCounts(got, stayRows) || w.objects(staying...) != 3 {
		t.Fatalf("the other user's data changed: %+v, were %+v", got, stayRows)
	}
	if got := w.shared(); !sameCounts(got, shared) {
		t.Fatalf("tables that belong to no user changed: %+v, were %+v", got, shared)
	}
}
