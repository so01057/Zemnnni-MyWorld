package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/comment"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/report"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/setting"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/migrations"
)

const (
	reportOwner = "01itreportowner00000000000"
	reportOther = "01itreportother00000000000"
	reportPager = "01itreportpager00000000000"
	reportOften = "01itreportoften00000000000"
	reportsPath = "/api/v1/blog/reports"
)

/* The users these tests save as. */
var reportConfig = platform.Config{ReportUserIDs: []string{reportOwner, reportOther, reportPager, reportOften,
	"keepdaily", "wholerelease", "newerdaily"}}

type reportAPI struct {
	t    *testing.T
	base string
}

/*
call sends a request as user. A plain user id carries no role, as a request with a personal API
key does; "<id> ADMIN" adds one. Every answer must forbid caching.
*/
func (a reportAPI) call(method, path, user string, body any) (int, string) {
	a.t.Helper()
	status, text, _ := a.do(method, path, user, body)
	return status, text
}

func (a reportAPI) do(method, path, user string, body any) (int, string, http.Header) {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			a.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, a.base+reportsPath+path, rd)
	if err != nil {
		a.t.Fatal(err)
	}
	id, role, _ := strings.Cut(user, " ")
	if id != "" {
		req.Header.Set("X-User-Id", id)
	}
	if role != "" {
		req.Header.Set("X-User-Role", role)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	if got := resp.Header.Get("Cache-Control"); got != "private, no-store" {
		a.t.Fatalf("%s %s: Cache-Control = %q", method, path, got)
	}
	return resp.StatusCode, string(b), resp.Header
}

func (a reportAPI) want(status int, method, path, user string, body any) string {
	a.t.Helper()
	got, text := a.call(method, path, user, body)
	if got != status {
		a.t.Fatalf("%s %s as %q = %d, want %d: %.300s", method, path, user, got, status, text)
	}
	return text
}

type reportPage struct {
	Items []struct {
		Kind, Key, Service, ReportDate, ReportDateText, Title, Summary, Path string
		Body                                                                 *string
	}
	HasNext    bool
	NextBefore *string
	Services   []string
}

func (a reportAPI) list(query, user string) reportPage {
	a.t.Helper()
	var r struct{ Data reportPage }
	decode(a.t, a.want(200, "GET", query, user, nil), &r)
	return r.Data
}

func (p reportPage) keys() string {
	var keys []string
	for _, x := range p.Items {
		keys = append(keys, x.Key)
	}
	return strings.Join(keys, ",")
}

func dailyBody(date string) map[string]any {
	return map[string]any{"kind": "daily", "key": date, "reportDate": date, "title": "지어낸 하루 보고", "summary": "지어낸 요약", "body": "## 지어낸 본문"}
}

func releaseBody(key, service, date string) map[string]any {
	return map[string]any{"kind": "release", "key": key, "service": service, "reportDate": date, "title": "지어낸 노트 " + key, "summary": "", "body": "본문"}
}

func plus(m map[string]any, key string, value any) map[string]any {
	out := map[string]any{key: value}
	for k, v := range m {
		if k != key {
			out[k] = v
		}
	}
	return out
}

/* The day the tests count from. Read once, so a run over midnight in Korea does not mix two days. */
var testsBegan = time.Now()

/* koreaDay is a date before that day in Korea. One day of margin on both sides keeps a run over midnight right. */
func koreaDay(daysAgo int) string {
	return testsBegan.In(time.FixedZone("KST", 9*60*60)).AddDate(0, 0, -daysAgo).Format("2006-01-02")
}

func reportDatabase(t *testing.T, name string) (context.Context, *pgxpool.Pool) {
	t.Helper()
	admin := os.Getenv("BLOG_IT_ADMIN_URL")
	if admin == "" {
		t.Skip("BLOG_IT_ADMIN_URL not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, admin, name)
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return ctx, pool
}

type outboxRow struct {
	UserID, Service, Type, Title, Body, Path, Level, DedupeKey string
}

func outbox(t *testing.T, ctx context.Context, pool *pgxpool.Pool) []outboxRow {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT user_id, service, type, title, body, path, level, dedupe_key FROM bl_notify_outbox ORDER BY event_id`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[outboxRow])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func count(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func mustExec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
}

/*
TestIntegrationReports is the report API on a real Postgres: only the owner reaches a report,
saving again changes it without a second notification, and the public blog answers never hold one.
*/
func TestIntegrationReports(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	var logs bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(before)

	day := koreaDay(1)
	one := "/daily/" + day

	/* No user: 401 on every route, even one that does not exist. */
	for _, c := range [][2]string{{"POST", ""}, {"GET", ""}, {"GET", one}, {"DELETE", one}, {"GET", "/daily"}} {
		if text := api.want(401, c[0], c[1], "", nil); !strings.Contains(text, "COMMON401") {
			t.Fatalf("%v = %s", c, text)
		}
	}
	/* A role alone is not a user. */
	api.want(401, "GET", "", " ADMIN", nil)

	/* New, then the same key again: changed in place, one notification. */
	if text := api.want(201, "POST", "", reportOwner, dailyBody(day)); !strings.Contains(text, `"data":{"kind":"daily","key":"`+day+`","path":"/reports/daily/`+day+`"}`) {
		t.Fatalf("created = %s", text)
	}
	api.want(200, "POST", "", reportOwner, plus(dailyBody(day), "title", "고친 보고"))
	want := outboxRow{UserID: reportOwner, Service: "blog", Type: "report.daily", Title: "지어낸 하루 보고", Body: "지어낸 요약",
		Path: "/reports/daily/" + day, Level: "info", DedupeKey: "report.daily:" + day}
	if got := outbox(t, ctx, pool); len(got) != 1 || got[0] != want {
		t.Fatalf("outbox = %+v", got)
	}
	var detail struct {
		Data struct{ Title, Body, ReportDate, Service string }
	}
	decode(t, api.want(200, "GET", one, reportOwner, nil), &detail)
	if detail.Data.Title != "고친 보고" || detail.Data.Body != "## 지어낸 본문" || detail.Data.ReportDate != day || detail.Data.Service != "" {
		t.Fatalf("detail = %+v", detail.Data)
	}

	/* The same key in the other kind is another report. */
	api.want(201, "POST", "", reportOwner, releaseBody(day, "plan", day))
	if n := count(t, ctx, pool, `SELECT count(*) FROM bl_report WHERE user_id = $1 AND report_key = $2`, reportOwner, day); n != 2 {
		t.Fatalf("two kinds, same key = %d rows", n)
	}

	/* Someone else, ADMIN included, gets exactly the 404 of a report that does not exist. */
	blank := func(text, path string) string {
		var p map[string]any
		decode(t, text, &p)
		if p["instance"] != reportsPath+path {
			t.Fatalf("instance = %v", p["instance"])
		}
		delete(p, "instance")
		delete(p, "traceId")
		return fmt.Sprint(p)
	}
	missing := blank(api.want(404, "GET", "/daily/2020-01-01", reportOwner, nil), "/daily/2020-01-01")
	for _, user := range []string{reportOther, reportOther + " USER", reportOther + " ADMIN", reportOther + " ROLE_ADMIN"} {
		for _, method := range []string{"GET", "DELETE"} {
			for _, path := range []string{one, "/release/" + day} {
				if got := blank(api.want(404, method, path, user, nil), path); got != missing {
					t.Fatalf("%s %s as %s = %s, missing = %s", method, path, user, got, missing)
				}
			}
		}
		if page := api.list("", user); len(page.Items) != 0 {
			t.Fatalf("list as %s = %+v", user, page.Items)
		}
	}
	for _, path := range []string{"/weekly/" + day, "/daily/A", "/daily/a%2Fb", "/daily", "/daily/" + day + "/x"} {
		api.want(404, "GET", path, reportOwner, nil)
	}
	/* The other user's save of the same key makes their own report and leaves the owner's alone. */
	api.want(201, "POST", "", reportOther+" ADMIN", plus(dailyBody(day), "title", "다른 사람 보고"))
	if text := api.want(200, "GET", one, reportOwner, nil); !strings.Contains(text, "고친 보고") {
		t.Fatalf("owner's report after the other's save = %s", text)
	}
	api.want(200, "DELETE", one, reportOther, nil)
	api.want(200, "GET", one, reportOwner, nil)

	/* notify false: stored, no notification, not even when it is saved again with one. */
	sent := len(outbox(t, ctx, pool))
	quiet := plus(releaseBody("old-note", "infra", koreaDay(300)), "notify", false)
	api.want(201, "POST", "", reportOwner, quiet)
	api.want(200, "POST", "", reportOwner, releaseBody("old-note", "infra", day))
	if got := len(outbox(t, ctx, pool)); got != sent {
		t.Fatalf("notify false wrote %d notifications", got-sent)
	}

	refused := map[string]map[string]any{
		"service":    releaseBody("bad", "mail", day),
		"userId":     plus(dailyBody(day), "userId", reportOther),
		"title":      plus(dailyBody(day), "title", strings.Repeat("가", 201)),
		"summary":    plus(dailyBody(day), "summary", strings.Repeat("가", 201)),
		"body":       plus(dailyBody(day), "body", strings.Repeat("a", 64<<10+1)),
		"reportDate": releaseBody("bad", "plan", koreaDay(300)),
		"key":        releaseBody("Bad", "plan", day),
		"kind":       plus(dailyBody(day), "kind", "weekly"),
	}
	for field, body := range refused {
		var p struct {
			Code   string
			Errors map[string]string
		}
		decode(t, api.want(400, "POST", "", reportOwner, body), &p)
		if p.Code != "COMMON400" || p.Errors[field] == "" {
			t.Fatalf("%s: %+v", field, p)
		}
	}
	if text := api.want(400, "POST", "", reportOwner, plus(dailyBody(day), "service", "plan")); !strings.Contains(text, `"service"`) {
		t.Fatalf("daily with a service = %s", text)
	}
	/* The longest everything goes in, notification included. */
	longest := releaseBody(strings.Repeat("k", 80), "notify-app", day)
	longest["title"], longest["summary"], longest["body"] = strings.Repeat("가", 200), strings.Repeat("나", 200), strings.Repeat("a", 64<<10)
	api.want(201, "POST", "", reportOwner, longest)

	reportPaging(t, api)

	/* Nothing of a report in any public answer. */
	for _, path := range []string{"/posts?size=50", "/posts?q=" + "%EC%A7%80%EC%96%B4%EB%82%B8", "/posts?tag=plan", "/tags", "/categories", "/series", "/llms.txt", "/posts/" + day} {
		resp, err := http.Get(srv.URL + "/api/v1/blog" + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if s := string(b); strings.Contains(s, "지어낸") || strings.Contains(s, "고친 보고") || strings.Contains(s, "/reports/") || strings.Contains(s, reportOwner) {
			t.Fatalf("%s holds a report: %.300s", path, s)
		}
	}

	api.want(200, "DELETE", one, reportOwner, nil)
	api.want(404, "DELETE", one, reportOwner, nil)
	api.want(404, "GET", one, reportOwner, nil)
	if s := logs.String(); !strings.Contains(s, "kind=daily") || strings.Contains(s, "지어낸") || strings.Contains(s, "고친") || strings.Contains(s, reportOwner) {
		t.Fatalf("logs must name kind and key only: %s", s)
	}
}

/* reportPaging walks a third user's list: newest first, no bodies, the cursor survives a delete. */
func reportPaging(t *testing.T, api reportAPI) {
	t.Helper()
	const user = reportPager
	/* Two notes on one day, so the cursor has to split a day. */
	for _, x := range []struct {
		key, service string
		daysAgo      int
	}{{"c", "plan", 3}, {"a", "blog", 1}, {"d", "plan", 3}, {"b", "blog", 2}} {
		api.want(201, "POST", "", user, releaseBody(x.key, x.service, koreaDay(x.daysAgo)))
	}
	api.want(201, "POST", "", user, dailyBody(koreaDay(5)))
	all := api.list("", user)
	order := strings.Split(all.keys(), ",")
	if len(order) != 5 || order[0] != "a" || order[1] != "b" || order[4] != koreaDay(5) || all.HasNext || all.NextBefore != nil || len(all.Services) != 14 {
		t.Fatalf("list = %+v", all)
	}
	for _, x := range all.Items {
		if x.Body != nil || x.Path != "/reports/"+x.Kind+"/"+x.Key || !strings.HasSuffix(x.ReportDateText, "일") {
			t.Fatalf("item = %+v", x)
		}
	}
	page := api.list("?limit=3", user)
	if page.keys() != strings.Join(order[:3], ",") || !page.HasNext || page.NextBefore == nil {
		t.Fatalf("first page = %+v", page)
	}
	if next := api.list("?limit=3&before="+*page.NextBefore, user); next.keys() != strings.Join(order[3:], ",") || next.HasNext {
		t.Fatalf("second page, nothing deleted = %+v", next)
	}
	/* The cursor of a report that is gone still works. */
	api.want(200, "DELETE", "/release/"+order[2], user, nil)
	rest := api.list("?limit=3&before="+*page.NextBefore, user)
	if rest.keys() != strings.Join(order[3:], ",") || rest.HasNext {
		t.Fatalf("second page = %+v", rest)
	}
	if got := api.list("?kind=daily", user).keys(); got != order[4] {
		t.Fatalf("daily = %s", got)
	}
	if got := api.list("?kind=release&service=blog", user).keys(); got != "a,b" {
		t.Fatalf("blog releases = %s", got)
	}
	if got := api.list("?limit=1000", user); len(got.Items) != 4 {
		t.Fatalf("limit above the most = %+v", got)
	}
	for _, query := range []string{"?kind=weekly", "?service=mail", "?limit=0", "?limit=-1", "?limit=x", "?before=x"} {
		api.want(400, "GET", query, user, nil)
	}
}

/* The same new report sent many times at once: one row, one 201, one notification. */
func TestIntegrationReportsAtOnce(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_race")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	day := koreaDay(1)
	const senders = report.MaxUserSaves
	status := make([]int, senders)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range senders {
		body, err := json.Marshal(dailyBody(day))
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			<-start
			req, _ := http.NewRequest("POST", srv.URL+reportsPath, bytes.NewReader(body))
			req.Header.Set("X-User-Id", reportOwner)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			resp.Body.Close()
			status[i] = resp.StatusCode
		})
	}
	close(start)
	wg.Wait()
	created, changed := 0, 0
	for _, s := range status {
		switch s {
		case 201:
			created++
		case 200:
			changed++
		}
	}
	if created != 1 || changed != senders-1 {
		t.Fatalf("status = %v", status)
	}
	if got := api.list("", reportOwner); len(got.Items) != 1 {
		t.Fatalf("list = %+v", got.Items)
	}
	if got := outbox(t, ctx, pool); len(got) != 1 {
		t.Fatalf("outbox = %+v", got)
	}
}

/* Past the limit the oldest of that user and kind go, and nothing else does. */
func TestIntegrationReportsKeepLimit(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_keep")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	const fill = `INSERT INTO bl_report (report_id, user_id, kind, report_key, service, report_date, title, body_md, create_dt)
		SELECT upper(left($1 || $2, 8)) || lpad(n::text, 18, '0'), $1, $2, 'old-' || n, CASE WHEN $2 = 'release' THEN 'plan' END,
			DATE '2020-01-01' + n::int, 'x', 'x', now() FROM generate_series(1, $3::int) n`
	mustExec(t, ctx, pool, fill, "keepdaily", "daily", 400)
	mustExec(t, ctx, pool, fill, "wholerelease", "release", 2000)
	const size = `SELECT count(*) FROM bl_report WHERE user_id = $1 AND kind = $2`
	left := func(user, key string) int {
		return count(t, ctx, pool, `SELECT count(*) FROM bl_report WHERE user_id = $1 AND report_key = $2`, user, key)
	}

	api.want(201, "POST", "", "keepdaily", releaseBody("note", "plan", koreaDay(1)))
	if n := count(t, ctx, pool, size, "keepdaily", "daily"); n != 400 {
		t.Fatalf("a release must not remove a daily: %d", n)
	}
	api.want(201, "POST", "", "keepdaily", dailyBody(koreaDay(1)))
	if n := count(t, ctx, pool, size, "keepdaily", "daily"); n != 400 || left("keepdaily", "old-1") != 0 || left("keepdaily", "old-2") != 1 || left("keepdaily", koreaDay(1)) != 1 {
		t.Fatalf("daily kept %d", n)
	}
	api.want(200, "POST", "", "keepdaily", dailyBody(koreaDay(1)))
	if left("keepdaily", "old-2") != 1 || left("keepdaily", "note") != 1 {
		t.Fatal("changing a report must remove none")
	}
	api.want(201, "POST", "", "wholerelease", releaseBody("note", "plan", koreaDay(1)))
	if n := count(t, ctx, pool, size, "wholerelease", "release"); n != 2000 || left("wholerelease", "old-1") != 0 || left("wholerelease", "note") != 1 {
		t.Fatalf("release kept %d", n)
	}

	/* Full of newer ones: the new one is the oldest and goes at once, so nothing is notified. */
	mustExec(t, ctx, pool, fill, "newerdaily", "daily", 400)
	mustExec(t, ctx, pool, `UPDATE bl_report SET report_date = '2100-01-01' WHERE user_id = 'newerdaily'`)
	api.want(201, "POST", "", "newerdaily", dailyBody(koreaDay(1)))
	if n := count(t, ctx, pool, size, "newerdaily", "daily"); n != 400 || left("newerdaily", koreaDay(1)) != 0 {
		t.Fatalf("newer daily kept %d", n)
	}
	const sent = `SELECT count(*) FROM bl_notify_outbox WHERE user_id = $1`
	if gone, kept := count(t, ctx, pool, sent, "newerdaily"), count(t, ctx, pool, sent, "wholerelease"); gone != 0 || kept != 1 {
		t.Fatalf("notifications: %d of the one that is gone, %d of the one that stayed", gone, kept)
	}
}

/* A save that fails at commit leaves neither the report nor its notification. */
func TestIntegrationReportsRollBack(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_rollback")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	mustExec(t, ctx, pool, `CREATE FUNCTION it_refuse() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'made-up failure at commit'; END $$ LANGUAGE plpgsql`)
	mustExec(t, ctx, pool, `CREATE CONSTRAINT TRIGGER it_refuse AFTER INSERT ON bl_report DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION it_refuse()`)
	if text := api.want(500, "POST", "", reportOwner, dailyBody(koreaDay(1))); strings.Contains(text, "made-up") {
		t.Fatalf("500 = %s", text)
	}
	if n := count(t, ctx, pool, `SELECT (SELECT count(*) FROM bl_report) + (SELECT count(*) FROM bl_notify_outbox) + (SELECT count(*) FROM bl_report_usage)`); n != 0 {
		t.Fatalf("rows left = %d", n)
	}
	mustExec(t, ctx, pool, `DROP TRIGGER it_refuse ON bl_report`)
	api.want(201, "POST", "", reportOwner, dailyBody(koreaDay(1)))
	if got := outbox(t, ctx, pool); len(got) != 1 {
		t.Fatalf("outbox = %+v", got)
	}
}

/* Withdrawal removes that user's reports, comments and unsent notifications, and nobody else's. Twice is once. */
func TestIntegrationReportsWithdrawal(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_withdraw")
	srv := httptest.NewServer(Router(pool, reportConfig))
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	for _, user := range []string{reportOwner, reportOther} {
		api.want(201, "POST", "", user, dailyBody(koreaDay(1)))
		api.want(201, "POST", "", user, releaseBody("note", "auth", koreaDay(1)))
		mustExec(t, ctx, pool, `INSERT INTO bl_comment (comment_id, post_id, author_user_id, author_name, body, create_dt)
			SELECT upper(left(md5($1), 26)), post_id, $1, '지어낸', '댓글', now() FROM bl_post LIMIT 1`, user)
	}
	remove := removeUser(comment.NewService(comment.NewRepository(pool), setting.NewService(setting.NewRepository(pool)), ""),
		report.NewService(report.NewRepository(pool), time.Now))
	/* A cleanup that fails says so: the event is then not acknowledged. */
	mustExec(t, ctx, pool, `ALTER TABLE bl_report RENAME TO bl_report_away`)
	if err := remove(ctx, reportOwner); err == nil {
		t.Fatal("a failed cleanup must return its error")
	}
	mustExec(t, ctx, pool, `ALTER TABLE bl_report_away RENAME TO bl_report`)
	for range 2 {
		if err := remove(ctx, reportOwner); err != nil {
			t.Fatal(err)
		}
	}
	const rows = `SELECT (SELECT count(*) FROM bl_report WHERE user_id = $1) + (SELECT count(*) FROM bl_notify_outbox WHERE user_id = $1)
		+ (SELECT count(*) FROM bl_comment WHERE author_user_id = $1) + (SELECT count(*) FROM bl_report_usage WHERE user_id = $1)`
	if gone, kept := count(t, ctx, pool, rows, reportOwner), count(t, ctx, pool, rows, reportOther); gone != 0 || kept != 6 {
		t.Fatalf("withdrawn user has %d rows, the other %d", gone, kept)
	}
	api.want(404, "GET", "/release/note", reportOwner, nil)
}

/* Through the API with a fixed clock: the day turns at midnight in Korea, not in UTC. */
func TestIntegrationReportsKoreanMidnight(t *testing.T) {
	_, pool := reportDatabase(t, "myworld_blog_it_report_midnight")
	now := time.Date(2027, 1, 1, 14, 59, 59, 0, time.UTC)
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route(BasePath, report.NewHandler(report.NewService(report.NewRepository(pool), func() time.Time { return now }), reportConfig.ReportUserIDs).Routes)
	srv := httptest.NewServer(r)
	defer srv.Close()
	api := reportAPI{t, srv.URL}
	api.want(400, "POST", "", reportOwner, dailyBody("2027-01-02"))
	api.want(201, "POST", "", reportOwner, dailyBody("2026-12-25"))
	now = now.Add(time.Second)
	api.want(201, "POST", "", reportOwner, dailyBody("2027-01-02"))
	api.want(400, "POST", "", reportOwner, dailyBody("2026-12-25"))
	old := releaseBody("old", "plan", "2026-01-02")
	api.want(400, "POST", "", reportOwner, old)
	api.want(201, "POST", "", reportOwner, plus(old, "notify", false))
	api.want(400, "POST", "", reportOwner, plus(plus(old, "notify", false), "reportDate", "2026-01-01"))
}

/* Migration 00008 up, down and up again over a database that holds posts and reports. */
func TestIntegrationReportsMigrationRoundTrip(t *testing.T) {
	ctx, pool := reportDatabase(t, "myworld_blog_it_report_migration")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("bl_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	const tables = `SELECT count(*) FROM information_schema.tables WHERE table_name IN ('bl_report', 'bl_report_usage', 'bl_notify_outbox')`
	posts := count(t, ctx, pool, `SELECT count(*) FROM bl_post`)
	mustExec(t, ctx, pool, `INSERT INTO bl_report (report_id, user_id, kind, report_key, report_date, title, body_md, create_dt)
		VALUES ('01ITREPORT0000000000000000', 'u', 'daily', '2027-01-01', '2027-01-01', 'x', 'x', now())`)
	if _, err := p.DownTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if n := count(t, ctx, pool, tables); n != 0 {
		t.Fatalf("tables after down = %d", n)
	}
	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if n, after := count(t, ctx, pool, tables), count(t, ctx, pool, `SELECT count(*) FROM bl_post`); n != 3 || after != posts {
		t.Fatalf("after up again: tables = %d, posts = %d of %d", n, after, posts)
	}
}
