package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/platform"
)

// TestIntegration runs against a real Postgres. It needs BLOG_IT_ADMIN_URL, an admin
// connection to a throwaway server (verify.sh e2e points it at the local stack's Postgres).
// Without it the test is skipped, so plain `go test` stays fast and offline.
func TestIntegration(t *testing.T) {
	admin := os.Getenv("BLOG_IT_ADMIN_URL")
	if admin == "" {
		t.Skip("BLOG_IT_ADMIN_URL not set")
	}
	ctx := context.Background()
	pool := freshDatabase(t, ctx, admin, "myworld_blog_it")

	dir := t.TempDir()
	cfg := platform.Config{PostsDir: filepath.Join(dir, "posts"), ConfigFile: filepath.Join(dir, "blog.config.json")}
	write(t, cfg.ConfigFile, `{"categories":[{"code":"go-study","name":"Go 공부","sortOrder":1}],
		"series":[{"code":"go-intro","title":"Go 입문","description":"설명"}]}`)
	write(t, filepath.Join(cfg.PostsDir, "2026/12/first/index.md"), postFile("first", "2026-12-01", 1, "## 시작\n\n:::callout{type=tip}\n팁\n:::\n"))
	write(t, filepath.Join(cfg.PostsDir, "2026/12/first/flow.png"), "png")
	write(t, filepath.Join(cfg.PostsDir, "2026/12/second/index.md"), postFile("second", "2026-12-02", 2, "본문"))

	res, err := Prepare(ctx, pool, cfg)
	if err != nil || res.Inserted != 2 {
		t.Fatalf("first sync: %+v %v", res, err)
	}
	if res, err = Prepare(ctx, pool, cfg); err != nil || res.Unchanged != 2 || res.Inserted+res.Updated != 0 {
		t.Fatalf("second sync must change nothing: %+v %v", res, err)
	}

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
	decode(t, get("/api/v1/blog/posts?tag=GO", 200), &list)
	if list.Data.TotalElements != 2 || list.Data.Items[0].Slug != "second" ||
		list.Data.Items[0].PublishDateText != "2026년 12월 2일" || strings.Join(list.Data.Items[0].Tags, ",") != "go,test" {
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
		len(detail.Data.Related) != 1 {
		t.Fatalf("detail = %+v", detail.Data)
	}

	if md := get("/api/v1/blog/posts/first.md", 200); !strings.Contains(md, "> **팁:** 팁") || strings.Contains(md, ":::") {
		t.Fatalf("plain md = %q", md)
	}
	get("/api/v1/blog/assets/first/flow.png", 200)
	get("/api/v1/blog/assets/first/..%2f..%2fblog.config.json", 404)
	if !strings.Contains(get("/api/v1/blog/posts/missing", 404), "COMMON404") {
		t.Fatal("missing post must answer the ProblemDetail code")
	}
	if !strings.Contains(get("/api/v1/blog/tags", 200), `"postCount":2`) {
		t.Fatal("tags must count posts")
	}
	if !strings.Contains(get("/api/v1/blog/llms.txt", 200), "(/api/v1/blog/posts/first.md)") {
		t.Fatal("llms.txt must link the plain markdown")
	}
	get("/health", 200)

	commentFlow(t, srv.URL)

	if err := os.RemoveAll(filepath.Join(cfg.PostsDir, "2026/12/second")); err != nil {
		t.Fatal(err)
	}
	if res, err = Prepare(ctx, pool, cfg); err != nil || res.Deactivated != 1 {
		t.Fatalf("removed post must be deactivated: %+v %v", res, err)
	}
	get("/api/v1/blog/posts/second", 404)
}

func postFile(slug, date string, order int, body string) string {
	return "---\ntitle: " + slug + "\nslug: " + slug + "\ndate: " + date +
		"\ncategory: go-study\ntags: [go, test]\nseries: go-intro\nseriesOrder: " +
		strconv.Itoa(order) + "\nsummary: 요약 " + slug + "\n---\n\n" + body
}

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
