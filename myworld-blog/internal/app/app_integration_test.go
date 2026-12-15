package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/migrations"
)

// TestIntegration runs against a real Postgres: the migrated posts, the admin post API, the
// public read API, and comments. It needs BLOG_IT_ADMIN_URL, an admin
// connection to a throwaway server (verify.sh e2e points it at the local stack's Postgres).
// Without it the test is skipped, so plain `go test` stays fast and offline.
func TestIntegration(t *testing.T) {
	admin := os.Getenv("BLOG_IT_ADMIN_URL")
	if admin == "" {
		t.Skip("BLOG_IT_ADMIN_URL not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, admin, "myworld_blog_it")

	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}

	cfg := platform.Config{PostsDir: t.TempDir(), BlogWebURL: "https://blog.example.test"}
	write(t, filepath.Join(cfg.PostsDir, "2026/12/go-first-service/flow.png"), "png")

	srv := httptest.NewServer(Router(pool, cfg))
	defer srv.Close()
	get := func(path string, wantStatus int) string {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != wantStatus {
			t.Fatalf("GET %s = %d, want %d: %s", path, resp.StatusCode, wantStatus, b)
		}
		return string(b)
	}

	migratedPosts(t, get)
	adminFlow(t, srv.URL, get)

	var list struct {
		Data struct {
			Items []struct {
				Slug            string   `json:"slug"`
				Tags            []string `json:"tags"`
				PublishDateText string   `json:"publishDateText"`
			} `json:"items"`
			TotalElements int `json:"totalElements"`
		} `json:"data"`
	}
	decode(t, get("/api/v1/blog/posts?tag=TEST", 200), &list)
	if list.Data.TotalElements != 2 || list.Data.Items[0].Slug != "second" ||
		list.Data.Items[0].PublishDateText != "2026년 12월 2일" || strings.Join(list.Data.Items[0].Tags, ",") != "fresh-tag,go,test" {
		t.Fatalf("list = %+v", list.Data)
	}

	var detail struct {
		Data struct {
			Body         string                  `json:"body"`
			TOC          []struct{ ID string }   `json:"toc"`
			NextInSeries *struct{ Slug string }  `json:"nextInSeries"`
			Related      []struct{ Slug string } `json:"related"`
		} `json:"data"`
	}
	decode(t, get("/api/v1/blog/posts/first", 200), &detail)
	if !strings.Contains(detail.Data.Body, ":::callout") || len(detail.Data.TOC) != 1 ||
		detail.Data.NextInSeries == nil || detail.Data.NextInSeries.Slug != "second" ||
		!strings.Contains(fmt.Sprint(detail.Data.Related), "second") {
		t.Fatalf("detail = %+v", detail.Data)
	}

	if md := get("/api/v1/blog/posts/first.md", 200); !strings.Contains(md, "> **팁:** 팁") || strings.Contains(md, ":::") {
		t.Fatalf("plain md = %q", md)
	}
	get("/api/v1/blog/assets/go-first-service/flow.png", 200)
	get("/api/v1/blog/assets/go-first-service/..%2f..%2f..%2fsecret.png", 404)
	get("/api/v1/blog/assets/first/flow.png", 404)
	if !strings.Contains(get("/api/v1/blog/posts/missing", 404), "COMMON404") {
		t.Fatal("missing post must answer the ProblemDetail code")
	}
	if !strings.Contains(get("/api/v1/blog/llms.txt", 200), "(/api/v1/blog/posts/first.md)") {
		t.Fatal("llms.txt must link the plain markdown")
	}
	get("/health", 200)

	commentFlow(t, srv.URL)
}

// migratedPosts checks that the post migrations left the posts that used to live in blog/posts,
// published, with their bodies, tags, categories and series.
func migratedPosts(t *testing.T, get func(string, int) string) {
	t.Helper()
	var list struct {
		Data struct {
			Items []struct {
				Slug string `json:"slug"`
			} `json:"items"`
			TotalElements int `json:"totalElements"`
		} `json:"data"`
	}
	decode(t, get("/api/v1/blog/posts?size=50", 200), &list)
	if list.Data.TotalElements != migratedCount {
		t.Fatalf("migrated posts = %d, want %d", list.Data.TotalElements, migratedCount)
	}
	var detail struct {
		Data struct {
			Title       string   `json:"title"`
			Body        string   `json:"body"`
			Tags        []string `json:"tags"`
			SeriesCode  string   `json:"seriesCode"`
			SeriesOrder int      `json:"seriesOrder"`
			PublishDate string   `json:"publishDate"`
		} `json:"data"`
	}
	decode(t, get("/api/v1/blog/posts/go-first-service", 200), &detail)
	d := detail.Data
	if !strings.HasPrefix(d.Title, "Spring 개발자의 첫 Go 서비스") || !strings.Contains(d.Body, "```mermaid") ||
		strings.Join(d.Tags, ",") != "chi,go,goose,pgx,spring,testing" || d.SeriesCode != "go-intro" ||
		d.SeriesOrder != 2 || d.PublishDate != "2026-12-08" {
		t.Fatalf("migrated go-first-service = %+v", d)
	}
	if !strings.Contains(get("/api/v1/blog/categories", 200), `"code":"go-study"`) ||
		!strings.Contains(get("/api/v1/blog/series", 200), `"code":"myworld-platform"`) {
		t.Fatal("categories and series must come from the migration")
	}
}

// migratedCount is how many posts the post migrations (00005 and later) move into the database.
const migratedCount = 16

func freshDatabase(t *testing.T, ctx context.Context, adminURL, name string) *pgxpool.Pool {
	t.Helper()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	for _, q := range []string{"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name} {
		if _, err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	pc, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	pc.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func decode(t *testing.T, body string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}

// adminFlow writes two posts through the admin API and moves them through every status:
// admin only, drafts stay private, publish dates, tags made on save, duplicate slugs and codes.
func adminFlow(t *testing.T, base string, get func(string, int) string) {
	t.Helper()
	call := func(method, path string, body any, role string, want int) string {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, base+"/api/v1/blog/admin"+path, rd)
		req.Header.Set("Content-Type", "application/json")
		if role != "" {
			req.Header.Set("X-User-Id", "01itadmin000000000000000000")
			req.Header.Set("X-User-Role", role)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, b)
		}
		return string(b)
	}
	const admin = "ROLE_ADMIN"
	type postView struct {
		PostID          string   `json:"postId"`
		Status          string   `json:"status"`
		StatusName      string   `json:"statusName"`
		Public          bool     `json:"public"`
		Tags            []string `json:"tags"`
		PublishDate     string   `json:"publishDate"`
		PublishDateText string   `json:"publishDateText"`
		PublicURL       string   `json:"publicUrl"`
		Body            string   `json:"body"`
	}
	view := func(s string) postView {
		var r struct{ Data postView }
		decode(t, s, &r)
		return r.Data
	}

	call("GET", "/posts", nil, "", 401)
	call("GET", "/posts", nil, "ROLE_USER", 403)

	call("POST", "/categories", map[string]any{"code": "it-cat", "name": "통합", "sortOrder": 9}, admin, 201)
	call("POST", "/categories", map[string]any{"code": "it-cat", "name": "다시"}, admin, 409)
	call("POST", "/categories", map[string]any{"code": "Bad Code", "name": "x"}, admin, 400)
	if !strings.Contains(call("PUT", "/categories/it-cat", map[string]any{"name": "통합 테스트", "sortOrder": 9}, admin, 200), `"name":"통합 테스트"`) {
		t.Fatal("category rename must answer the new name")
	}
	call("PUT", "/categories/no-such", map[string]any{"name": "x"}, admin, 404)
	call("POST", "/series", map[string]any{"code": "it-series", "title": "통합 시리즈", "description": "설명"}, admin, 201)
	if !strings.Contains(call("GET", "/series", nil, admin, 200), `"code":"it-series"`) {
		t.Fatal("series list must include the new series")
	}
	if !strings.Contains(call("GET", "/post-statuses", nil, admin, 200), `{"code":"DRAFT","name":"초안"}`) {
		t.Fatal("post statuses must come from bl_post_status")
	}

	input := func(slug string, order int, tags ...string) map[string]any {
		return map[string]any{"slug": slug, "title": slug, "summary": "요약 " + slug, "categoryCode": "it-cat",
			"seriesCode": "it-series", "seriesOrder": order, "tags": tags,
			"body": "## 시작\n\n:::callout{type=tip}\n팁\n:::\n"}
	}
	first := view(call("POST", "/posts", input("first", 1, "Go", "test"), admin, 201))
	if first.Status != "DRAFT" || first.StatusName != "초안" || first.Public || first.PublishDateText != "날짜 없음" ||
		strings.Join(first.Tags, ",") != "go,test" {
		t.Fatalf("new post = %+v", first)
	}
	get("/api/v1/blog/posts/first", 404)
	if !strings.Contains(call("GET", "/posts?status=draft", nil, admin, 200), `"slug":"first"`) {
		t.Fatal("admin list must show drafts")
	}
	call("POST", "/posts", input("first", 3), admin, 409)
	call("POST", "/posts", map[string]any{"slug": "x", "title": "x", "body": "x", "categoryCode": "no-such"}, admin, 400)

	published := view(call("PUT", "/posts/"+first.PostID+"/status", map[string]any{"status": "PUBLISHED", "publishDate": "2026-12-01"}, admin, 200))
	if published.Status != "PUBLISHED" || !published.Public || published.PublishDateText != "2026년 12월 1일" ||
		published.PublicURL != "https://blog.example.test/posts/first" {
		t.Fatalf("published = %+v", published)
	}

	second := view(call("POST", "/posts", input("second", 2, "go", "test"), admin, 201))
	call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "PUBLISHED", "publishDate": "2026-12-02"}, admin, 200)
	get("/api/v1/blog/posts/second", 200)

	edited := input("second", 2, "go", "test", "Fresh-Tag")
	edited["body"] = "본문을 고쳤다"
	if v := view(call("PUT", "/posts/"+second.PostID, edited, admin, 200)); v.Body != "본문을 고쳤다" || len(v.Tags) != 3 {
		t.Fatalf("edited = %+v", v)
	}
	if !strings.Contains(get("/api/v1/blog/tags", 200), `"code":"fresh-tag"`) {
		t.Fatal("saving a post must create its new tag")
	}
	call("PUT", "/posts/"+second.PostID, input("first", 2), admin, 409)

	if v := view(call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "DRAFT"}, admin, 200)); v.Public {
		t.Fatalf("unpublished = %+v", v)
	}
	get("/api/v1/blog/posts/second", 404)
	if v := view(call("GET", "/posts/"+second.PostID, nil, admin, 200)); v.PublishDate != "2026-12-02" || v.PublicURL != "" {
		t.Fatalf("an unpublished post must still show the date it will keep, without a public link: %+v", v)
	}
	if v := view(call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "PUBLISHED"}, admin, 200)); v.PublishDate != "2026-12-02" ||
		v.PublicURL != "https://blog.example.test/posts/second" {
		t.Fatalf("republishing must keep the first date: %+v", v)
	}
	call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "HIDDEN"}, admin, 200)
	if v := view(call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "PUBLISHED", "publishDate": "2026-12-05"}, admin, 200)); v.PublishDate != "2026-12-05" {
		t.Fatalf("republishing with a date must move it: %+v", v)
	}
	if !strings.Contains(get("/api/v1/blog/posts/second", 200), `"publishDate":"2026-12-05"`) {
		t.Fatal("the public post must show the new date")
	}
	call("PUT", "/posts/"+second.PostID+"/status", map[string]any{"status": "PUBLISHED", "publishDate": "2026-12-02"}, admin, 200)
	hidden := view(call("POST", "/posts", input("hidden", 3), admin, 201))
	if v := view(call("PUT", "/posts/"+hidden.PostID+"/status", map[string]any{"status": "HIDDEN"}, admin, 200)); v.Status != "HIDDEN" {
		t.Fatalf("hidden = %+v", v)
	}
	get("/api/v1/blog/posts/hidden", 404)
	call("PUT", "/posts/"+hidden.PostID+"/status", map[string]any{"status": "GONE"}, admin, 400)
	call("PUT", "/posts/no-such-id/status", map[string]any{"status": "DRAFT"}, admin, 404)
	call("GET", "/posts/no-such-id", nil, admin, 404)
}

// TestIntegrationUpgradeKeepsSyncedPosts is production's path: a database at version 3 already holds the
// posts the old startup sync wrote, with their own ULIDs and comments. Migrating up must keep
// each post_id, refresh the row from the files, and hide a post the files no longer have.
func TestIntegrationUpgradeKeepsSyncedPosts(t *testing.T) {
	adminURL := os.Getenv("BLOG_IT_ADMIN_URL")
	if adminURL == "" {
		t.Skip("BLOG_IT_ADMIN_URL not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_blog_it_upgrade")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("bl_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 3); err != nil {
		t.Fatal(err)
	}
	const syncedID, goneID = "01KSYNCED00000000000000000", "01KGONE0000000000000000000"
	for _, q := range []string{
		`INSERT INTO bl_category (category_code, name) VALUES ('go-study', '옛 이름')`,
		`INSERT INTO bl_post (post_id, slug, title, body_source, body_plain, body_hash, source_dir, category_code, publish_date, use_yn)
		 VALUES ('` + syncedID + `', 'go-first-service', '옛 제목', 'x', 'x', 'x', '2026/12/go-first-service', 'go-study', '2026-12-08', 'Y'),
		        ('` + goneID + `', 'removed-file', '지운 글', 'x', 'x', 'x', '2026/12/removed-file', 'go-study', '2026-12-01', 'N')`,
		`INSERT INTO bl_comment (comment_id, post_id, author_name, password_hash, body, create_dt)
		 VALUES ('01KCOMMENT0000000000000000', '` + syncedID + `', '독자', 'h', '좋은 글', now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var id, title, status, goneStatus, category string
	var comments int
	if err := pool.QueryRow(ctx, `SELECT p.post_id, p.title, p.status_code,
		(SELECT status_code FROM bl_post WHERE post_id = $1), (SELECT name FROM bl_category WHERE category_code = 'go-study'),
		(SELECT count(*) FROM bl_comment WHERE post_id = p.post_id)
		FROM bl_post p WHERE p.slug = 'go-first-service'`, goneID).Scan(&id, &title, &status, &goneStatus, &category, &comments); err != nil {
		t.Fatal(err)
	}
	if id != syncedID || !strings.HasPrefix(title, "Spring 개발자의 첫 Go 서비스") || status != "PUBLISHED" ||
		goneStatus != "HIDDEN" || category != "옛 이름" || comments != 1 {
		t.Fatalf("after upgrade: id=%s title=%q status=%s gone=%s category=%q comments=%d", id, title, status, goneStatus, category, comments)
	}
}
