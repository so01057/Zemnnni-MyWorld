package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/desktop"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/migrations"
)

/* putRelease writes made-up zip bytes where ops would put a version in the local bucket folder. */
func putRelease(t *testing.T, dir, version string, size int) ([]byte, string) {
	t.Helper()
	data := bytes.Repeat([]byte("made-up desktop zip "+version+" "), size/20+1)[:size]
	p := filepath.Join(dir, filepath.FromSlash(desktop.ObjectKey(version)))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:])
}

/*
releaseFlow is the desktop app's delivery against Postgres and the local bucket folder: only an
admin registers, a file that is missing or differs is refused, the same version twice is 409, a
second version takes over and the first comes back by activate, and only members read the latest
release and download its bytes with the headers the app relies on.
*/
func releaseFlow(t *testing.T, call userCall, base, dir, owner, adminID string) {
	t.Helper()
	const outsider = "01JITNOTMEMBER000000000000"
	data1, sum1 := putRelease(t, dir, "0.1.0", 70_000)
	body := func(version, sum string, size int) map[string]any {
		return map[string]any{"version": version, "fileName": desktop.FileName(version), "sha256": sum, "byteSize": size, "note": "지어낸 변경"}
	}

	if !strings.Contains(call(owner, "USER", http.MethodGet, "/review/desktop-releases/latest", nil, http.StatusNotFound), "REVIEW035") {
		t.Fatal("latest before any release must answer REVIEW035")
	}
	call(owner, "USER", http.MethodPost, "/review/admin/desktop-releases", body("0.1.0", sum1, len(data1)), http.StatusForbidden)
	call(owner, "USER", http.MethodGet, "/review/admin/desktop-releases", nil, http.StatusForbidden)
	for _, bad := range []map[string]any{body("0.1.0", sum1, len(data1)+1), body("0.1.0", strings.Repeat("0", 64), len(data1)),
		body("0.0.1", sum1, len(data1))} {
		if !strings.Contains(call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases", bad, http.StatusBadRequest), "REVIEW033") {
			t.Fatalf("%v must answer REVIEW033", bad)
		}
	}
	var first struct {
		Data desktop.Release `json:"data"`
	}
	decode(t, call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases", body("0.1.0", sum1, len(data1)), http.StatusCreated), &first)
	if first.Data.ActiveYn != "Y" || first.Data.ObjectKey != "desktop/autopost/0.1.0/autopost-0.1.0-win64.zip" {
		t.Fatalf("register = %+v", first.Data)
	}
	if !strings.Contains(call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases", body("0.1.0", sum1, len(data1)), http.StatusConflict), "REVIEW034") {
		t.Fatal("the same version again must answer REVIEW034")
	}
	data2, sum2 := putRelease(t, dir, "0.2.0", 90_000)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases", body("0.2.0", sum2, len(data2)), http.StatusCreated)

	var list struct {
		Data []desktop.Release `json:"data"`
	}
	decode(t, call(adminID, "ADMIN", http.MethodGet, "/review/admin/desktop-releases", nil, http.StatusOK), &list)
	if len(list.Data) != 2 || list.Data[0].Version != "0.2.0" || list.Data[0].ActiveYn != "Y" || list.Data[1].ActiveYn != "N" {
		t.Fatalf("list = %+v", list.Data)
	}

	download := func(user, role string, want int) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, base+BasePath+"/review/desktop-releases/latest/file", nil)
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, role)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		if resp.StatusCode != want {
			t.Fatalf("download as %s = %d, want %d", user, resp.StatusCode, want)
		}
		return resp
	}
	/* Not a member: 403 for the latest and the file, an admin who is not a member too. */
	call(outsider, "USER", http.MethodGet, "/review/desktop-releases/latest", nil, http.StatusForbidden)
	call(adminID, "ADMIN", http.MethodGet, "/review/desktop-releases/latest", nil, http.StatusForbidden)
	download(outsider, "USER", http.StatusForbidden)

	check := func(version, sum string, data []byte) {
		t.Helper()
		var latest struct {
			Data desktop.Latest `json:"data"`
		}
		decode(t, call(owner, "USER", http.MethodGet, "/review/desktop-releases/latest", nil, http.StatusOK), &latest)
		if latest.Data.Version != version || latest.Data.SHA256 != sum || latest.Data.ByteSize != int64(len(data)) ||
			latest.Data.Note == nil || *latest.Data.Note != "지어낸 변경" || latest.Data.URL != BasePath+"/review/desktop-releases/latest/file" {
			t.Fatalf("latest = %+v", latest.Data)
		}
		resp := download(owner, "USER", http.StatusOK)
		got, err := io.ReadAll(resp.Body)
		h := sha256.Sum256(got)
		if err != nil || hex.EncodeToString(h[:]) != sum || resp.Header.Get("Content-Type") != "application/zip" ||
			resp.Header.Get("Cache-Control") != "private, no-store" || resp.Header.Get("X-Content-Type-Options") != "nosniff" ||
			resp.Header.Get("Content-Disposition") != "attachment; filename*=UTF-8''"+desktop.FileName(version) ||
			resp.ContentLength != int64(len(data)) {
			t.Fatalf("download %s = %d bytes %v %v", version, len(got), resp.Header, err)
		}
	}
	check("0.2.0", sum2, data2)
	call(owner, "USER", http.MethodPost, "/review/admin/desktop-releases/"+first.Data.ReleaseID+"/activate", nil, http.StatusForbidden)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases/01JNOSUCHRELEASE0000000000/activate", nil, http.StatusNotFound)
	call(adminID, "ADMIN", http.MethodPost, "/review/admin/desktop-releases/"+first.Data.ReleaseID+"/activate", nil, http.StatusOK)
	check("0.1.0", sum1, data1)
}

/*
TestIntegrationDesktopRelease migrates a fresh database to 00008, then checks that 00009 adds the
release table, its one-active index and the members' policy row, that down takes them away, and
that up runs again.
*/
func TestIntegrationDesktopRelease(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_desktop")
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithTableName("yu_goose_db_version"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	state := func() (tables, policies int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name = 'yu_review_desktop_release'`).
			Scan(&tables); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_access_policy
			WHERE path_pattern = '/api/v1/yuunnmy/review/desktop-releases/**' AND access_level = 'SERVICE_MEMBER'`).Scan(&policies); err != nil {
			t.Fatal(err)
		}
		return tables, policies
	}
	insert := `INSERT INTO yu_review_desktop_release (release_id, version, file_name, object_key, byte_size, sha256, active_yn)
		VALUES ($1, $2, 'f', $3, 1, $4, $5)`
	sum := strings.Repeat("a", 64)
	for round := 1; round <= 2; round++ {
		if _, err := Prepare(ctx, pool, false); err != nil {
			t.Fatalf("up %d: %v", round, err)
		}
		if tb, n := state(); tb != 1 || n != 1 {
			t.Fatalf("up %d: tables %d, policy rows %d", round, tb, n)
		}
		if _, err := pool.Exec(ctx, insert, "01JITRELEASE00000000000001", "1.0.0", "k1", sum, "Y"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, insert, "01JITRELEASE00000000000002", "1.0.1", "k2", sum, "Y"); err == nil {
			t.Fatal("a second active release must be refused")
		}
		if _, err := pool.Exec(ctx, insert, "01JITRELEASE00000000000003", "1.0.2", "k3", strings.ToUpper(sum), "N"); err == nil {
			t.Fatal("an upper-case sum must be refused")
		}
		if _, err := pool.Exec(ctx, insert, "01JITRELEASE00000000000004", "1.0.0", "k4", sum, "N"); err == nil {
			t.Fatal("the same version twice must be refused")
		}
		if _, err := p.DownTo(ctx, 8); err != nil {
			t.Fatalf("00009 must go down cleanly: %v", err)
		}
		if tb, n := state(); tb != 0 || n != 0 {
			t.Fatalf("down %d: tables %d, policy rows %d", round, tb, n)
		}
	}
}
