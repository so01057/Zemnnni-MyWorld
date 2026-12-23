package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/desktop"
)

/* halfBucket is a bucket whose removal of a folder stops halfway: it removes the zip, leaves the rest and gives an error. */
type halfBucket struct {
	objectstore.Store
	calls int
}

func (b *halfBucket) DeletePrefix(ctx context.Context, prefix string) error {
	b.calls++
	version := strings.TrimSuffix(strings.TrimPrefix(prefix, "desktop/autopost/"), "/")
	if err := b.Store.Delete(ctx, desktop.ObjectKey(version)); err != nil {
		return err
	}
	return errors.New("made-up bucket failure")
}

/* errCode is the code of a service error, empty for any other error. */
func errCode(err error) string {
	var e *response.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

/*
TestIntegrationDesktopReleaseRemoval runs the repository's Deactivate and Delete on a real
Postgres: turning the active release off leaves none, the active release is not removed, a
release that is off loses its row and its folder, and a bucket that fails halfway still leaves no
row, with the version, the id and the prefix in the log.
*/
func TestIntegrationDesktopReleaseRemoval(t *testing.T) {
	adminURL := itAdminURL(t)
	ctx := context.Background()
	pool := freshDatabase(t, ctx, adminURL, "myworld_yuunnmy_it_desktop_removal")
	if _, err := Prepare(ctx, pool, false); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	dir := t.TempDir()
	files := objectstore.NewLocal(dir)
	svc := desktop.NewService(desktop.NewRepository(pool), files, BasePath+"/review")
	const admin, other = "01JITADMIN0000000000000001", "01JITADMIN0000000000000002"

	register := func(version string) *desktop.Release {
		t.Helper()
		data, sum := putRelease(t, dir, version, 3_000)
		r, err := svc.Register(ctx, desktop.Input{Version: version, FileName: desktop.FileName(version), SHA256: sum, ByteSize: int64(len(data))}, admin)
		if err != nil {
			t.Fatalf("register %s: %v", version, err)
		}
		return r
	}
	row := func(id string) (active, modifier string, found bool) {
		t.Helper()
		err := pool.QueryRow(ctx, `SELECT active_yn, modifier FROM yu_review_desktop_release WHERE release_id = $1`, id).Scan(&active, &modifier)
		if err != nil && !strings.Contains(err.Error(), "no rows") {
			t.Fatal(err)
		}
		return active, modifier, err == nil
	}
	actives := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM yu_review_desktop_release WHERE active_yn = 'Y'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exists := func(key string) bool {
		t.Helper()
		_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(key)))
		return err == nil
	}
	extra := func(version string) string {
		t.Helper()
		key := desktop.Dir(version) + "notes.txt"
		if err := files.Put(ctx, key, "text/plain", []byte("made-up")); err != nil {
			t.Fatal(err)
		}
		return key
	}

	first := register("0.1.0")
	second := register("0.2.0")

	/* activate → deactivate → no latest. */
	if r, err := svc.Activate(ctx, first.ReleaseID, admin); err != nil || r.ActiveYn != "Y" {
		t.Fatalf("activate = %+v %v", r, err)
	}
	if l, err := svc.Latest(ctx); err != nil || l.Version != "0.1.0" {
		t.Fatalf("latest after activate = %+v %v", l, err)
	}
	off, err := svc.Deactivate(ctx, first.ReleaseID, other)
	if err != nil || off.ActiveYn != "N" {
		t.Fatalf("deactivate = %+v %v", off, err)
	}
	if active, modifier, ok := row(first.ReleaseID); !ok || active != "N" || modifier != other {
		t.Fatalf("row after deactivate = %s by %s, found %v", active, modifier, ok)
	}
	if n := actives(); n != 0 {
		t.Fatalf("active releases after deactivate = %d", n)
	}
	if _, err := svc.Latest(ctx); errCode(err) != "REVIEW035" {
		t.Fatalf("latest after deactivate = %v", err)
	}
	if _, _, err := svc.OpenLatest(ctx); errCode(err) != "REVIEW035" {
		t.Fatalf("file after deactivate = %v", err)
	}
	if again, err := svc.Deactivate(ctx, first.ReleaseID, admin); err != nil || again.ActiveYn != "N" {
		t.Fatalf("deactivate again = %+v %v", again, err)
	}
	if _, modifier, _ := row(first.ReleaseID); modifier != admin {
		t.Fatalf("deactivate again records who did it, got %s", modifier)
	}
	if _, err := svc.Deactivate(ctx, "01JNOSUCHRELEASE0000000000", admin); errCode(err) != "REVIEW035" {
		t.Fatalf("deactivate an unknown id = %v", err)
	}
	if active, _, _ := row(second.ReleaseID); active != "N" {
		t.Fatalf("deactivate leaves the other release as it was, got %s", active)
	}

	/* The active release is not removed: 409, the row and the file stay. */
	if _, err := svc.Activate(ctx, second.ReleaseID, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Delete(ctx, second.ReleaseID); errCode(err) != "REVIEW041" {
		t.Fatalf("delete the active release = %v", err)
	}
	if active, _, ok := row(second.ReleaseID); !ok || active != "Y" || !exists(desktop.ObjectKey("0.2.0")) {
		t.Fatalf("a refused delete keeps the row (%v, %s) and the file", ok, active)
	}

	/* A release that is off: no row, no folder, the other version untouched. */
	note := extra("0.1.0")
	out, err := svc.Delete(ctx, first.ReleaseID)
	if err != nil || out.ReleaseID != first.ReleaseID || out.Version != "0.1.0" || out.FilesRemovedYn != "Y" || out.Warning != nil {
		t.Fatalf("delete = %+v %v", out, err)
	}
	if _, _, ok := row(first.ReleaseID); ok || exists(desktop.ObjectKey("0.1.0")) || exists(note) {
		t.Fatal("delete leaves the row or a file of the version")
	}
	if active, _, ok := row(second.ReleaseID); !ok || active != "Y" || !exists(desktop.ObjectKey("0.2.0")) {
		t.Fatal("delete touched another release")
	}
	if _, err := svc.Delete(ctx, first.ReleaseID); errCode(err) != "REVIEW035" {
		t.Fatalf("delete twice = %v", err)
	}
	if l, err := svc.Latest(ctx); err != nil || l.Version != "0.2.0" {
		t.Fatalf("latest after deleting an old release = %+v %v", l, err)
	}

	/* A bucket that fails halfway: the row is gone all the same, and the answer and the log say what is left. */
	third := register("0.3.0")
	if _, err := svc.Activate(ctx, second.ReleaseID, admin); err != nil {
		t.Fatal(err)
	}
	note = extra("0.3.0")
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(old)
	bucket := &halfBucket{Store: files}
	out, err = desktop.NewService(desktop.NewRepository(pool), bucket, BasePath+"/review").Delete(ctx, third.ReleaseID)
	slog.SetDefault(old)
	if err != nil || out.ReleaseID != third.ReleaseID || out.FilesRemovedYn != "N" || out.Warning == nil ||
		!strings.Contains(*out.Warning, "desktop/autopost/0.3.0/") || bucket.calls < 2 {
		t.Fatalf("delete with a broken bucket = %+v %v after %d tries", out, err, bucket.calls)
	}
	if _, _, ok := row(third.ReleaseID); ok {
		t.Fatal("no row is left pointing at a folder half removed")
	}
	if exists(desktop.ObjectKey("0.3.0")) || !exists(note) {
		t.Fatal("the made-up failure removes the zip and leaves the rest")
	}
	left := false
	for _, line := range strings.Split(logs.String(), "\n") {
		left = left || strings.Contains(line, `"level":"ERROR"`) && strings.Contains(line, `"version":"0.3.0"`) &&
			strings.Contains(line, `"releaseId":"`+third.ReleaseID+`"`) && strings.Contains(line, `"prefix":"desktop/autopost/0.3.0/"`)
	}
	if !left {
		t.Fatalf("the log names the version, the id and the prefix left: %s", logs.String())
	}
	if _, err := svc.Delete(ctx, third.ReleaseID); errCode(err) != "REVIEW035" {
		t.Fatalf("delete after the row is gone = %v", err)
	}
	if l, err := svc.Latest(ctx); err != nil || l.Version != "0.2.0" {
		t.Fatalf("latest after a broken bucket = %+v %v", l, err)
	}

	/* The same version registers again once ops puts the zip back, and removing it clears what was left. */
	again := register("0.3.0")
	if _, err := svc.Activate(ctx, second.ReleaseID, admin); err != nil {
		t.Fatal(err)
	}
	if out, err := svc.Delete(ctx, again.ReleaseID); err != nil || out.FilesRemovedYn != "Y" || exists(note) {
		t.Fatalf("delete again clears the folder = %+v %v", out, err)
	}
}
