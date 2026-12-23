package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/draftimport"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/internal/postadmin"
	"github.com/so01057/Zemnnni-MyWorld/myworld-blog/migrations"
)

// draftImportFlow is part of TestIntegration: merged PR drafts from a fake GitHub land in
// bl_post as DRAFT through the real repository and postadmin checks, once each.
func draftImportFlow(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	const repo = "owner/repo"
	merged := map[int]bool{7: true, 8: true, 9: true, 10: false}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		draft := func(pr int, slug, category, assoc string) map[string]any {
			body := draftimport.Marker + "\n````markdown\n---\ntitle: 자동 " + slug + "\nslug: " + slug + "\ncategory: " + category +
				"\ntags: [Go, auto]\n---\n\n## 본문\n\n```go\nx := 1\n```\n````\n"
			return map[string]any{"id": 9000 + pr, "body": body, "author_association": assoc,
				"issue_url":  fmt.Sprintf("%s/repos/%s/issues/%d", srv.URL, repo, pr),
				"created_at": "2026-12-20T01:00:00Z", "updated_at": "2026-12-20T01:00:00Z"}
		}
		switch {
		case r.URL.Path == "/repos/"+repo+"/issues/comments":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				draft(7, "auto-draft", "go-study", "OWNER"),
				draft(8, "stranger-draft", "go-study", "NONE"),
				draft(9, "auto-bad-category", "no-such", "OWNER"),
				draft(10, "auto-open", "go-study", "OWNER"),
			})
		case strings.HasPrefix(r.URL.Path, "/repos/"+repo+"/pulls/"):
			var n int
			_, _ = fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/repos/"+repo+"/pulls/"), "%d", &n)
			p := map[string]any{"state": "open", "merged_at": nil}
			if merged[n] {
				p = map[string]any{"state": "closed", "merged_at": "2026-12-20T02:00:00Z"}
			}
			_ = json.NewEncoder(w).Encode(p)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := draftimport.NewRepository(pool)
	posts := postadmin.NewService(postadmin.NewRepository(pool), "https://blog.example.test")
	im := draftimport.New(repo, store, posts, draftimport.Options{BaseURL: srv.URL})
	for i := 0; i < 2; i++ {
		if _, err := im.RunOnce(ctx); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	var n int
	var status, creator string
	var prNumber int
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (), status_code, creator, pr_number FROM bl_post WHERE slug = 'auto-draft'`).
		Scan(&n, &status, &creator, &prNumber); err != nil {
		t.Fatal(err)
	}
	if n != 1 || status != "DRAFT" || creator != draftimport.Actor || prNumber != 7 {
		t.Fatalf("imported post: n=%d status=%s creator=%s pr=%d", n, status, creator, prNumber)
	}
	statuses := map[int]string{}
	rows, err := pool.Query(ctx, `SELECT pr_number, status_code FROM bl_draft_import`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var pr int
		var s string
		if err := rows.Scan(&pr, &s); err != nil {
			t.Fatal(err)
		}
		statuses[pr] = s
	}
	if fmt.Sprint(statuses) != "map[7:SAVED 9:INVALID 10:WAITING]" {
		t.Fatalf("bl_draft_import = %v", statuses)
	}
	var strangers int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM bl_post WHERE slug IN ('stranger-draft', 'auto-bad-category', 'auto-open')`).Scan(&strangers); err != nil || strangers != 0 {
		t.Fatalf("only the owner's merged, valid draft is saved: %d %v", strangers, err)
	}
	if _, ok, err := store.Since(ctx); err != nil || !ok {
		t.Fatalf("cursor: %v %v", ok, err)
	}

	skipped := draftimport.Record{PRNumber: 11, CommentID: 9011, CommentUpdate: time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC), Reason: "크기 상한"}
	for i := 0; i < 2; i++ {
		if err := store.InsertTooLarge(ctx, skipped); err != nil {
			t.Fatalf("too large row %d: %v", i, err)
		}
	}
	if x, ok, err := store.Find(ctx, 11); err != nil || !ok || x.Status != draftimport.StatusInvalid || x.CommentID != 9011 ||
		x.CommentBody != "" || x.Reason != "크기 상한" {
		t.Fatalf("a skipped comment's row: %+v %v %v", x, ok, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM bl_draft_import WHERE pr_number = 11`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("a skipped comment must have one row: %d %v", n, err)
	}
	if err := store.InsertTooLarge(ctx, draftimport.Record{PRNumber: 7, CommentID: 9999, Reason: "크기 상한"}); err != nil {
		t.Fatal(err)
	}
	if x, _, err := store.Find(ctx, 7); err != nil || x.Status != draftimport.StatusSaved {
		t.Fatalf("a PR that has a row keeps it: %+v %v", x, err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM bl_draft_import WHERE pr_number = 7`); err != nil {
		t.Fatal(err)
	}
	if _, err := im.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var postID, rowPostID string
	if err := pool.QueryRow(ctx, `SELECT p.post_id, d.post_id FROM bl_post p JOIN bl_draft_import d ON d.pr_number = 7
		WHERE p.slug = 'auto-draft' AND d.status_code = 'SAVED'`).Scan(&postID, &rowPostID); err != nil || postID != rowPostID {
		t.Fatalf("a run that lost its row must find its own post, not save another: %v %s %s", err, postID, rowPostID)
	}
}

// TestIntegrationDraftImportMigrationDown runs migration 00007 down and up again.
func TestIntegrationDraftImportMigrationDown(t *testing.T) {
	adminURL := os.Getenv("BLOG_IT_ADMIN_URL")
	if adminURL == "" {
		t.Skip("BLOG_IT_ADMIN_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := freshDatabase(t, ctx, adminURL, "myworld_blog_it_draft_down")
	if err := Prepare(ctx, pool); err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("bl_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 6); err != nil {
		t.Fatalf("down: %v", err)
	}
	var tables int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name LIKE 'bl_draft_import%'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("down must drop the import tables: %d %v", tables, err)
	}
	if err := Prepare(ctx, pool); err != nil {
		t.Fatalf("up again: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM bl_draft_import_status`).Scan(&tables); err != nil || tables != 5 {
		t.Fatalf("statuses after up: %d %v", tables, err)
	}
}
