package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/platform"
)

// TestIntegration runs against a real Postgres: migrations, the review admin API, a collection
// from a fake Naver (made-up list JSON and pages, never the real site), resume, and stats. It needs
// YUUNNMY_IT_ADMIN_URL, an admin connection to a throwaway server. Without it the test is
// skipped, so plain `go test` stays fast and offline.
/* itAdminURL is the Postgres admin connection of the integration tests; without it they skip. */
func itAdminURL(t *testing.T) string {
	t.Helper()
	adminURL := os.Getenv("YUUNNMY_IT_ADMIN_URL")
	if adminURL == "" {
		t.Skip("YUUNNMY_IT_ADMIN_URL not set")
	}
	return adminURL
}

func TestIntegration(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}

	naver := newFakeNaver(t)
	defer naver.Close()
	claude := newFakeClaudeAPI(t)
	cfg := platform.Config{NaverBlogID: "fake-blog", NaverBaseURL: naver.URL, RequestDelay: time.Second,
		Storage: platform.StorageConfig{LocalDir: t.TempDir()},
		LLM: platform.LLMConfig{Mode: "api-then-cli", APIKey: itKey, APIBaseURL: claude.URL, Model: "model-small",
			ModelStrong: "model-strong", CLIPath: os.Args[0], CLIToken: itToken, DailyLimit: 6}}
	svc := New(ctx, pool, cfg)
	srv := httptest.NewServer(svc.Handler)
	defer srv.Close()
	call := caller(t, srv.URL)

	call(http.MethodPost, "/admin/collect", nil, "", http.StatusUnauthorized)
	call(http.MethodPost, "/admin/collect", nil, "USER", http.StatusForbidden)
	call(http.MethodGet, "/admin/stats", nil, "USER", http.StatusForbidden)

	var started struct {
		Data struct {
			RunID  string `json:"runId"`
			Status string `json:"status"`
		} `json:"data"`
	}
	decode(t, call(http.MethodPost, "/admin/collect", map[string]int{"limit": 0}, "ADMIN", http.StatusCreated), &started)
	if started.Data.Status != "RUNNING" {
		t.Fatalf("start = %+v", started.Data)
	}
	/* Each post waits at least a second, so the first run is still going. */
	if !strings.Contains(call(http.MethodPost, "/admin/collect", nil, "ADMIN", http.StatusConflict), "REVIEW002") {
		t.Fatal("a second run must answer REVIEW002")
	}
	svc.Review.Wait()

	type run struct {
		RunID        string  `json:"runId"`
		Status       string  `json:"status"`
		NewCount     int     `json:"newCount"`
		SkippedCount int     `json:"skippedCount"`
		FailedCount  int     `json:"failedCount"`
		Error        *string `json:"error"`
	}
	var runs struct {
		Data []run `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/collect-runs", nil, "ADMIN", http.StatusOK), &runs)
	if len(runs.Data) != 1 || runs.Data[0].RunID != started.Data.RunID || runs.Data[0].Status != "DONE" ||
		runs.Data[0].NewCount != 3 || runs.Data[0].SkippedCount != 1 || runs.Data[0].FailedCount != 0 {
		t.Fatalf("runs = %+v", runs.Data)
	}

	var page struct {
		Data struct {
			Items []struct {
				LogNo      string `json:"logNo"`
				Title      string `json:"title"`
				BlockCount int    `json:"blockCount"`
				ImageCount int    `json:"imageCount"`
				Source     string `json:"source"`
			} `json:"items"`
			TotalElements int `json:"totalElements"`
		} `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/posts?page=0", nil, "ADMIN", http.StatusOK), &page)
	if page.Data.TotalElements != 3 || page.Data.Items[0].BlockCount != 13 || page.Data.Items[0].ImageCount != 5 ||
		page.Data.Items[0].Source != "UNKNOWN" || page.Data.Items[2].LogNo != "1002" {
		t.Fatalf("posts = %+v", page.Data)
	}

	var legacy struct {
		Data struct {
			Editor      string `json:"editor"`
			PublishedAt string `json:"publishedAt"`
			Blocks      []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"blocks"`
		} `json:"data"`
	}
	decode(t, call(http.MethodGet, "/admin/posts/1002", nil, "ADMIN", http.StatusOK), &legacy)
	if legacy.Data.Editor != "LEGACY" || legacy.Data.PublishedAt != "2015-06-01T00:00:00+09:00" ||
		len(legacy.Data.Blocks) != 1 || !strings.HasPrefix(legacy.Data.Blocks[0].Text, "첫 줄이에요") {
		t.Fatalf("legacy = %+v", legacy.Data)
	}
	call(http.MethodGet, "/admin/posts/9999", nil, "ADMIN", http.StatusNotFound)

	call(http.MethodPatch, "/admin/posts/1001", map[string]string{"source": "AI"}, "ADMIN", http.StatusBadRequest)
	call(http.MethodPatch, "/admin/posts/9999", map[string]string{"source": "GEMINI"}, "ADMIN", http.StatusNotFound)
	if !strings.Contains(call(http.MethodPatch, "/admin/posts/1001", map[string]string{"source": "GEMINI"}, "ADMIN", http.StatusOK), `"source":"GEMINI"`) {
		t.Fatal("source must change to GEMINI")
	}

	type stats struct {
		Data struct {
			Overall struct {
				Posts int `json:"posts"`
				Emoji struct {
					Total int `json:"total"`
				} `json:"emoji"`
			} `json:"overall"`
			Months []struct {
				Month string `json:"month"`
				Posts int    `json:"posts"`
			} `json:"months"`
		} `json:"data"`
	}
	var all, gemini stats
	decode(t, call(http.MethodGet, "/admin/stats?from=2024-01-01&to=2024-12-31", nil, "ADMIN", http.StatusOK), &all)
	if all.Data.Overall.Posts != 2 || all.Data.Overall.Emoji.Total != 6 || len(all.Data.Months) != 1 || all.Data.Months[0].Month != "2024-03" {
		t.Fatalf("stats = %+v", all.Data)
	}
	decode(t, call(http.MethodGet, "/admin/stats?source=gemini", nil, "ADMIN", http.StatusOK), &gemini)
	if gemini.Data.Overall.Posts != 1 {
		t.Fatalf("gemini stats = %+v", gemini.Data)
	}
	call(http.MethodGet, "/admin/stats?from=2024/01/01", nil, "ADMIN", http.StatusBadRequest)

	/* A second run fetches no post again: everything is stored or private. */
	fetched := naver.posts.Load()
	call(http.MethodPost, "/admin/collect", nil, "ADMIN", http.StatusCreated)
	svc.Review.Wait()
	decode(t, call(http.MethodGet, "/admin/collect-runs", nil, "ADMIN", http.StatusOK), &runs)
	if runs.Data[0].Status != "DONE" || runs.Data[0].NewCount != 0 || runs.Data[0].SkippedCount != 4 || naver.posts.Load() != fetched+1 {
		t.Fatalf("second run = %+v, post requests %d -> %d (only the private one again)", runs.Data[0], fetched, naver.posts.Load())
	}

	/* Without a blog id collection is off, with the reason. */
	off := httptest.NewServer(New(ctx, pool, platform.Config{NaverBaseURL: naver.URL}).Handler)
	defer off.Close()
	if !strings.Contains(caller(t, off.URL)(http.MethodPost, "/admin/collect", nil, "ADMIN", http.StatusBadRequest), "REVIEW001") {
		t.Fatal("empty blog id must answer REVIEW001")
	}

	/* A run a stopped process left RUNNING is closed when the next server takes over. */
	if _, err := pool.Exec(ctx, `INSERT INTO yu_review_collect_run (run_id, started_at, status) VALUES ('01JTESTINTERRUPTED00000000', now(), 'RUNNING')`); err != nil {
		t.Fatal(err)
	}
	if err := CloseInterrupted(ctx, pool, false, afterNow()); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM yu_review_collect_run WHERE run_id = '01JTESTINTERRUPTED00000000'`).Scan(&status); err != nil || status != "FAILED" {
		t.Fatalf("interrupted run = %q, %v", status, err)
	}

	styleGuideFlow(t, ctx, pool, svc, srv.URL, claude)
	accessFlow(t, ctx, pool)
	reviewFlow(t, ctx, pool, claude, naver.URL)
	blogIDStaysHidden(t, ctx, pool)

	resp, err := http.Get(srv.URL + "/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health = %v, %v", resp, err)
	}
	_ = resp.Body.Close()
}

/* fakeNaver serves a made-up blog from the collect fixtures: two list pages and four posts, one private. */
type fakeNaver struct {
	*httptest.Server
	posts atomic.Int64
}

func newFakeNaver(t *testing.T) *fakeNaver {
	read := func(name string) []byte {
		b, err := os.ReadFile("../review/collect/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	pages := map[string]string{
		"1": `{"postList":[{"logNo":"1004","title":"%EB%91%90+%EB%B2%88%EC%A7%B8","addDate":"2024. 4. 1.","categoryNo":"3"},` +
			`{"logNo":"1003","title":"x","addDate":"2024. 3. 20.","categoryNo":"3"}],"totalCount":"4","memo":"it\'s"}`,
		"2": `{"postList":[{"logNo":"1002","title":"%EC%98%9B","addDate":"2015. 6. 1.","categoryNo":"1"},` +
			`{"logNo":"1001","title":"y","addDate":"2024. 3. 15.","categoryNo":"3"}],"totalCount":"4"}`,
	}
	posts := map[string][]byte{"1001": read("smarteditor.html"), "1002": read("legacy.html"), "1003": read("private.html"), "1004": read("smarteditor.html")}
	f := &fakeNaver{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("blogId") != "fake-blog":
			http.NotFound(w, r)
		case r.URL.Path == "/PostTitleListAsync.naver":
			p, ok := pages[q.Get("currentPage")]
			if !ok {
				p = pages["2"]
			}
			_, _ = w.Write([]byte(p))
		case r.URL.Path == "/PostView.naver":
			f.posts.Add(1)
			_, _ = w.Write(posts[q.Get("logNo")])
		default:
			http.NotFound(w, r)
		}
	}))
	return f
}

func caller(t *testing.T, base string) func(method, path string, body any, role string, want int) string {
	return featureCaller(t, base, "/review")
}

func featureCaller(t *testing.T, base, feature string) func(method, path string, body any, role string, want int) string {
	return func(method, path string, body any, role string, want int) string {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, base+BasePath+feature+path, rd)
		req.Header.Set("Content-Type", "application/json")
		if role != "" {
			req.Header.Set(authheader.HeaderUserID, "it-"+strings.ToLower(role))
			req.Header.Set(authheader.HeaderUserRole, role)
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

func decode(t *testing.T, body string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}
