package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
)

/* memStore keeps the releases in memory, one active at most, like the repository. */
type memStore struct {
	mu   sync.Mutex
	rels []Release
}

func (m *memStore) List(context.Context) ([]Release, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Release, 0, len(m.rels))
	for i := len(m.rels) - 1; i >= 0; i-- {
		out = append(out, m.rels[i])
	}
	return out, nil
}

func (m *memStore) find(match func(Release) bool) (*Release, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rels {
		if match(r) {
			return &r, nil
		}
	}
	return nil, nil
}

func (m *memStore) Active(context.Context) (*Release, error) {
	return m.find(func(r Release) bool { return r.ActiveYn == "Y" })
}

func (m *memStore) Get(_ context.Context, id string) (*Release, error) {
	return m.find(func(r Release) bool { return r.ReleaseID == id })
}

func (m *memStore) VersionExists(_ context.Context, v string) (bool, error) {
	r, err := m.find(func(r Release) bool { return r.Version == v })
	return r != nil, err
}

func (m *memStore) Register(_ context.Context, rel Release, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.rels {
		if m.rels[i].Version == rel.Version {
			return errDuplicate
		}
		m.rels[i].ActiveYn = "N"
	}
	m.rels = append(m.rels, rel)
	return nil
}

func (m *memStore) Activate(_ context.Context, id, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for i := range m.rels {
		found = found || m.rels[i].ReleaseID == id
	}
	if !found {
		return false, nil
	}
	for i := range m.rels {
		m.rels[i].ActiveYn = map[bool]string{true: "Y", false: "N"}[m.rels[i].ReleaseID == id]
	}
	return true, nil
}

func (m *memStore) Deactivate(_ context.Context, id, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.rels {
		if m.rels[i].ReleaseID == id {
			m.rels[i].ActiveYn = "N"
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) Delete(_ context.Context, id string) (*Release, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.rels {
		if r.ReleaseID != id {
			continue
		}
		if r.ActiveYn == "Y" {
			return &r, errActive
		}
		m.rels = append(m.rels[:i], m.rels[i+1:]...)
		return &r, nil
	}
	return nil, nil
}

/* zip makes made-up bytes for a version, puts them at its key, and gives the registration body. */
func zip(t *testing.T, files objectstore.Store, version string, size int) ([]byte, Input) {
	t.Helper()
	data := bytes.Repeat([]byte("made-up zip "+version+" "), size/10+1)[:size]
	if err := files.Put(context.Background(), ObjectKey(version), "application/zip", data); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	note := "지어낸 변경 내용\n둘째 줄"
	return data, Input{Version: version, FileName: FileName(version), SHA256: hex.EncodeToString(sum[:]), ByteSize: int64(size), Note: &note}
}

func code(err error) string {
	var e *response.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestRegisterChecksTheBucket(t *testing.T) {
	ctx := context.Background()
	files := objectstore.NewLocal(t.TempDir())
	store := &memStore{}
	svc := NewService(store, files, "/api/v1/yuunnmy/review")

	if _, err := svc.Latest(ctx); code(err) != "REVIEW035" {
		t.Fatalf("latest before any release = %v", err)
	}
	_, in := zip(t, files, "0.1.0", 1000)

	missing := in
	missing.Version, missing.FileName = "0.0.9", FileName("0.0.9")
	if _, err := svc.Register(ctx, missing, "admin"); code(err) != "REVIEW033" || !strings.Contains(err.(*response.Error).Fields["objectKey"], ObjectKey("0.0.9")) {
		t.Fatalf("a version with no file = %v", err)
	}
	bigger := in
	bigger.ByteSize++
	if _, err := svc.Register(ctx, bigger, "admin"); code(err) != "REVIEW033" || err.(*response.Error).Fields["byteSize"] == "" {
		t.Fatalf("another size = %v", err)
	}
	wrong := in
	wrong.SHA256 = strings.Repeat("0", 64)
	if _, err := svc.Register(ctx, wrong, "admin"); code(err) != "REVIEW033" || err.(*response.Error).Fields["sha256"] == "" {
		t.Fatalf("another sum = %v", err)
	}
	if len(store.rels) != 0 {
		t.Fatalf("a refused registration must add nothing: %+v", store.rels)
	}

	upper := in
	upper.SHA256 = strings.ToUpper(in.SHA256)
	first, err := svc.Register(ctx, upper, "admin")
	if err != nil || first.ActiveYn != "Y" || first.SHA256 != in.SHA256 || first.ObjectKey != "desktop/autopost/0.1.0/autopost-0.1.0-win64.zip" ||
		first.Note == nil || *first.Note != "지어낸 변경 내용\n둘째 줄" {
		t.Fatalf("register = %+v %v", first, err)
	}
	if _, err := svc.Register(ctx, in, "admin"); code(err) != "REVIEW034" {
		t.Fatalf("the same version again = %v", err)
	}

	_, in2 := zip(t, files, "0.2.0", 2000)
	second, err := svc.Register(ctx, in2, "admin")
	if err != nil {
		t.Fatal(err)
	}
	latest, err := svc.Latest(ctx)
	if err != nil || latest.Version != "0.2.0" || latest.ByteSize != 2000 || latest.URL != "/api/v1/yuunnmy/review/desktop-releases/latest/file" {
		t.Fatalf("latest = %+v %v", latest, err)
	}
	if r, _ := store.Get(ctx, first.ReleaseID); r.ActiveYn != "N" {
		t.Fatal("registering turns the older release off")
	}

	if _, err := svc.Activate(ctx, "01JNOSUCHRELEASE0000000000", "admin"); code(err) != "REVIEW035" {
		t.Fatalf("unknown id = %v", err)
	}
	back, err := svc.Activate(ctx, first.ReleaseID, "admin")
	if err != nil || back.ActiveYn != "Y" {
		t.Fatalf("roll back = %+v %v", back, err)
	}
	if latest, _ := svc.Latest(ctx); latest.Version != "0.1.0" {
		t.Fatalf("latest after roll back = %+v", latest)
	}
	if err := files.Delete(ctx, ObjectKey("0.2.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Activate(ctx, second.ReleaseID, "admin"); code(err) != "REVIEW033" {
		t.Fatalf("activating a release whose file left = %v", err)
	}
}

func TestInputCheck(t *testing.T) {
	sum := strings.Repeat("a", 64)
	long := strings.Repeat("가", MaxNote+1)
	bell := "줄\a"
	cases := []struct {
		name  string
		in    Input
		field string
	}{
		{"version empty", Input{FileName: FileName(""), SHA256: sum, ByteSize: 1}, "version"},
		{"version slash", Input{Version: "1/2", FileName: FileName("1/2"), SHA256: sum, ByteSize: 1}, "version"},
		{"version dots", Input{Version: "..", FileName: FileName(".."), SHA256: sum, ByteSize: 1}, "version"},
		{"version long", Input{Version: strings.Repeat("1", 31), SHA256: sum, ByteSize: 1}, "version"},
		{"other file name", Input{Version: "1.0.0", FileName: "autopost-1.0.0.zip", SHA256: sum, ByteSize: 1}, "fileName"},
		{"short sum", Input{Version: "1.0.0", FileName: FileName("1.0.0"), SHA256: "abc", ByteSize: 1}, "sha256"},
		{"zero size", Input{Version: "1.0.0", FileName: FileName("1.0.0"), SHA256: sum}, "byteSize"},
		{"too big", Input{Version: "1.0.0", FileName: FileName("1.0.0"), SHA256: sum, ByteSize: MaxBytes + 1}, "byteSize"},
		{"long note", Input{Version: "1.0.0", FileName: FileName("1.0.0"), SHA256: sum, ByteSize: 1, Note: &long}, "note"},
		{"control in note", Input{Version: "1.0.0", FileName: FileName("1.0.0"), SHA256: sum, ByteSize: 1, Note: &bell}, "note"},
	}
	for _, c := range cases {
		_, err := c.in.check()
		var e *response.Error
		if !errors.As(err, &e) || e.Code != "COMMON400" || e.Fields[c.field] == "" {
			t.Errorf("%s = %v", c.name, err)
		}
	}
	blank := "  \r\n "
	r, err := Input{Version: "1.0.0-beta+2", FileName: FileName("1.0.0-beta+2"), SHA256: sum, ByteSize: 1, Note: &blank}.check()
	if err != nil || r.Note != nil || r.ObjectKey != "desktop/autopost/1.0.0-beta+2/autopost-1.0.0-beta+2-win64.zip" {
		t.Fatalf("ok input = %+v %v", r, err)
	}
}

type memberSet map[string]bool

func (m memberSet) IsMember(_ context.Context, userID string) (bool, error) { return m[userID], nil }

const (
	itMember = "01JDESKTOPMEMBER0000000000"
	itAdmin  = "01JDESKTOPADMIN00000000000"
	itOther  = "01JDESKTOPOTHER00000000000"
)

func server(t *testing.T) (*httptest.Server, objectstore.Store) {
	t.Helper()
	return serverOn(t, objectstore.NewLocal(t.TempDir()))
}

func serverOn(t *testing.T, files objectstore.Store) (*httptest.Server, objectstore.Store) {
	t.Helper()
	h := NewHandler(NewService(&memStore{}, files, "/api/v1/yuunnmy/review"), memberSet{itMember: true})
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	r.Route("/api/v1/yuunnmy/review", h.Routes)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv, files
}

func do(t *testing.T, srv *httptest.Server, user, role, method, path string, body any) *http.Response {
	t.Helper()
	var rd io.Reader
	if body != nil {
		j, _ := json.Marshal(body)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, srv.URL+"/api/v1/yuunnmy/review"+path, rd)
	if user != "" {
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, role)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

/*
openFiles is a bucket that counts the files it opened and did not get back yet. A download's
client has the whole body before the handler closes the file, and Windows refuses to delete an
open file, so a test that deletes a file it just downloaded waits for open first.
*/
type openFiles struct {
	objectstore.Store
	open sync.WaitGroup
}

func (o *openFiles) Open(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	rc, size, err := o.Store.Open(ctx, key)
	if err != nil {
		return nil, 0, err
	}
	o.open.Add(1)
	return &openFile{ReadCloser: rc, done: sync.OnceFunc(o.open.Done)}, size, nil
}

type openFile struct {
	io.ReadCloser
	done func()
}

func (f *openFile) Close() error {
	defer f.done()
	return f.ReadCloser.Close()
}

func TestHandlerRolesAndDownload(t *testing.T) {
	bucket := &openFiles{Store: objectstore.NewLocal(t.TempDir())}
	srv, files := serverOn(t, bucket)
	data, in := zip(t, files, "1.2.3", 300_000)

	for _, c := range []struct {
		user, role string
		want       int
	}{{"", "", http.StatusUnauthorized}, {itMember, "USER", http.StatusForbidden}} {
		if got := do(t, srv, c.user, c.role, http.MethodPost, "/admin/desktop-releases", in).StatusCode; got != c.want {
			t.Fatalf("register as %q = %d, want %d", c.user, got, c.want)
		}
	}
	if got := do(t, srv, itMember, "USER", http.MethodGet, "/desktop-releases/latest", nil).StatusCode; got != http.StatusNotFound {
		t.Fatalf("latest before registering = %d", got)
	}
	if got := do(t, srv, itAdmin, "ADMIN", http.MethodPost, "/admin/desktop-releases", in).StatusCode; got != http.StatusCreated {
		t.Fatalf("register = %d", got)
	}
	if got := do(t, srv, itMember, "USER", http.MethodGet, "/admin/desktop-releases", nil).StatusCode; got != http.StatusForbidden {
		t.Fatalf("list as a member = %d", got)
	}
	if got := do(t, srv, itAdmin, "ADMIN", http.MethodGet, "/admin/desktop-releases", nil).StatusCode; got != http.StatusOK {
		t.Fatalf("list = %d", got)
	}

	/* A non-member, an admin too, gets neither the latest release nor its file. */
	for _, p := range []string{"/desktop-releases/latest", "/desktop-releases/latest/file"} {
		for _, u := range []struct{ id, role string }{{itOther, "USER"}, {itAdmin, "ADMIN"}} {
			if got := do(t, srv, u.id, u.role, http.MethodGet, p, nil).StatusCode; got != http.StatusForbidden {
				t.Fatalf("%s as %s = %d", p, u.id, got)
			}
		}
	}

	var latest struct {
		Data Latest `json:"data"`
	}
	if err := json.NewDecoder(do(t, srv, itMember, "USER", http.MethodGet, "/desktop-releases/latest", nil).Body).Decode(&latest); err != nil {
		t.Fatal(err)
	}
	if latest.Data.Version != "1.2.3" || latest.Data.FileName != "autopost-1.2.3-win64.zip" || latest.Data.ByteSize != 300_000 ||
		latest.Data.SHA256 != in.SHA256 || latest.Data.URL != "/api/v1/yuunnmy/review/desktop-releases/latest/file" {
		t.Fatalf("latest = %+v", latest.Data)
	}

	resp := do(t, srv, itMember, "USER", http.MethodGet, "/desktop-releases/latest/file", nil)
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("file = %d %d bytes %v", resp.StatusCode, len(body), err)
	}
	for k, want := range map[string]string{
		"Content-Type":           "application/zip",
		"Content-Length":         "300000",
		"Content-Disposition":    "attachment; filename*=UTF-8''autopost-1.2.3-win64.zip",
		"Cache-Control":          "private, no-store",
		"X-Content-Type-Options": "nosniff",
	} {
		if got := resp.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	bucket.open.Wait()
	/* The file left the bucket: 404, not an empty download. */
	if err := files.Delete(context.Background(), ObjectKey("1.2.3")); err != nil {
		t.Fatal(err)
	}
	if got := do(t, srv, itMember, "USER", http.MethodGet, "/desktop-releases/latest/file", nil).StatusCode; got != http.StatusNotFound {
		t.Fatalf("file gone = %d", got)
	}
}

/*
brokenFiles is a bucket whose first fail removals of a folder stop halfway: each removes the zip,
leaves the rest and gives an error.
*/
type brokenFiles struct {
	objectstore.Store
	fail, calls int
}

func (b *brokenFiles) DeletePrefix(ctx context.Context, prefix string) error {
	b.calls++
	if b.calls > b.fail {
		return b.Store.DeletePrefix(ctx, prefix)
	}
	version := strings.TrimSuffix(strings.TrimPrefix(prefix, "desktop/autopost/"), "/")
	if err := b.Store.Delete(ctx, ObjectKey(version)); err != nil {
		return err
	}
	return errors.New("made-up bucket failure")
}

/* brokenStore is a database whose removal fails after reading the row. */
type brokenStore struct{ *memStore }

func (b brokenStore) Delete(ctx context.Context, id string) (*Release, error) {
	r, _ := b.Get(ctx, id)
	return r, errors.New("made-up database failure")
}

/* captureLogs sends the default logger's lines to the buffer it gives back, until the test ends. */
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

/* logged tells whether one captured line holds every part. */
func logged(buf *bytes.Buffer, parts ...string) bool {
	for _, line := range strings.Split(buf.String(), "\n") {
		all := true
		for _, p := range parts {
			all = all && strings.Contains(line, p)
		}
		if all {
			return true
		}
	}
	return false
}

func TestDeactivateAndDelete(t *testing.T) {
	ctx := context.Background()
	files := objectstore.NewLocal(t.TempDir())
	store := &memStore{}
	svc := NewService(store, files, "/api/v1/yuunnmy/review")
	_, in1 := zip(t, files, "0.1.0", 1000)
	_, in2 := zip(t, files, "0.2.0", 1000)
	first, err := svc.Register(ctx, in1, "admin")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Register(ctx, in2, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if err := files.Put(ctx, Dir("0.1.0")+"notes.txt", "text/plain", []byte("made-up")); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Delete(ctx, second.ReleaseID); code(err) != "REVIEW041" {
		t.Fatalf("deleting the active release = %v", err)
	}
	if _, err := svc.Delete(ctx, "01JNOSUCHRELEASE0000000000"); code(err) != "REVIEW035" {
		t.Fatalf("deleting an unknown id = %v", err)
	}
	if _, err := svc.Deactivate(ctx, "01JNOSUCHRELEASE0000000000", "admin"); code(err) != "REVIEW035" {
		t.Fatalf("turning off an unknown id = %v", err)
	}

	off, err := svc.Deactivate(ctx, second.ReleaseID, "admin")
	if err != nil || off.ActiveYn != "N" {
		t.Fatalf("deactivate = %+v %v", off, err)
	}
	if _, err := svc.Latest(ctx); code(err) != "REVIEW035" {
		t.Fatalf("latest after turning off = %v", err)
	}
	if _, _, err := svc.OpenLatest(ctx); code(err) != "REVIEW035" {
		t.Fatalf("file after turning off = %v", err)
	}
	if again, err := svc.Deactivate(ctx, second.ReleaseID, "admin"); err != nil || again.ActiveYn != "N" {
		t.Fatalf("turning off again = %+v %v", again, err)
	}

	logs := captureLogs(t)
	failing := NewService(brokenStore{store}, files, "/api/v1/yuunnmy/review")
	if _, err := failing.Delete(ctx, first.ReleaseID); err == nil || code(err) != "" {
		t.Fatalf("a database failure must be an error = %v", err)
	}
	if !logged(logs, "삭제 실패", `"version":"0.1.0"`, `"releaseId":"`+first.ReleaseID+`"`) {
		t.Fatalf("the failure log names the version and the id: %s", logs)
	}
	for _, k := range []string{ObjectKey("0.1.0"), Dir("0.1.0") + "notes.txt"} {
		rc, _, err := files.Open(ctx, k)
		if err != nil {
			t.Fatalf("a database failure keeps %s = %v", k, err)
		}
		_ = rc.Close()
	}

	out, err := svc.Delete(ctx, first.ReleaseID)
	if err != nil || out.ReleaseID != first.ReleaseID || out.Version != "0.1.0" || out.FilesRemovedYn != "Y" || out.Warning != nil {
		t.Fatalf("delete = %+v %v", out, err)
	}
	if r, _ := store.Get(ctx, first.ReleaseID); r != nil {
		t.Fatal("the row is gone")
	}
	for _, k := range []string{ObjectKey("0.1.0"), Dir("0.1.0") + "notes.txt"} {
		if _, _, err := files.Open(ctx, k); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s after delete = %v", k, err)
		}
	}
	rc, _, err := files.Open(ctx, ObjectKey("0.2.0"))
	if err != nil {
		t.Fatalf("another version's file stays = %v", err)
	}
	_ = rc.Close()
	if _, err := svc.Delete(ctx, first.ReleaseID); code(err) != "REVIEW035" {
		t.Fatalf("deleting twice = %v", err)
	}
}

/* notes puts a second made-up file in the folder of a version and gives its key. */
func notes(t *testing.T, files objectstore.Store, version string) string {
	t.Helper()
	key := Dir(version) + "notes.txt"
	if err := files.Put(context.Background(), key, "text/plain", []byte("made-up")); err != nil {
		t.Fatal(err)
	}
	return key
}

func TestDeleteWhenTheBucketFails(t *testing.T) {
	ctx := context.Background()
	files := objectstore.NewLocal(t.TempDir())
	store := &memStore{}
	register := func(svc *Service, version string) *Release {
		t.Helper()
		_, in := zip(t, files, version, 1000)
		r, err := svc.Register(ctx, in, "admin")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Deactivate(ctx, r.ReleaseID, "admin"); err != nil {
			t.Fatal(err)
		}
		return r
	}

	/* A removal that stops halfway once: the same prefix is tried again and the folder is cleared. */
	once := &brokenFiles{Store: files, fail: 1}
	svc := NewService(store, once, "/api/v1/yuunnmy/review")
	svc.retryWait = 0
	logs := captureLogs(t)
	r := register(svc, "0.3.0")
	left := notes(t, files, "0.3.0")
	out, err := svc.Delete(ctx, r.ReleaseID)
	if err != nil || out.FilesRemovedYn != "Y" || out.Warning != nil || once.calls != 2 {
		t.Fatalf("delete with one bucket failure = %+v %v after %d tries", out, err, once.calls)
	}
	if _, _, err := files.Open(ctx, left); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatalf("the retry clears what the first try left = %v", err)
	}
	if !logged(logs, "파일 지우기 실패", `"version":"0.3.0"`, `"releaseId":"`+r.ReleaseID+`"`, `"prefix":"desktop/autopost/0.3.0/"`, `"try":1`) {
		t.Fatalf("each failed try is logged: %s", logs)
	}

	/* A bucket that keeps failing: the row is gone all the same, and the answer and the log say what is left. */
	always := &brokenFiles{Store: files, fail: 100}
	svc = NewService(store, always, "/api/v1/yuunnmy/review")
	svc.retryWait = 0
	r = register(svc, "0.4.0")
	left = notes(t, files, "0.4.0")
	out, err = svc.Delete(ctx, r.ReleaseID)
	if err != nil || out.ReleaseID != r.ReleaseID || out.Version != "0.4.0" || out.FilesRemovedYn != "N" || out.Warning == nil ||
		!strings.Contains(*out.Warning, "desktop/autopost/0.4.0/") || always.calls != removeTries {
		t.Fatalf("delete with a broken bucket = %+v %v after %d tries", out, err, always.calls)
	}
	if got, _ := store.Get(ctx, r.ReleaseID); got != nil {
		t.Fatal("no row is left pointing at a folder half removed")
	}
	rc, _, err := files.Open(ctx, left)
	if err != nil {
		t.Fatalf("the made-up failure leaves %s = %v", left, err)
	}
	_ = rc.Close()
	if !logged(logs, "버킷 파일이 남음", `"level":"ERROR"`, `"version":"0.4.0"`, `"releaseId":"`+r.ReleaseID+`"`, `"prefix":"desktop/autopost/0.4.0/"`) {
		t.Fatalf("the log names the version, the id and the prefix left: %s", logs)
	}
	if _, err := svc.Delete(ctx, r.ReleaseID); code(err) != "REVIEW035" {
		t.Fatalf("deleting again = %v", err)
	}
	if _, err := svc.Latest(ctx); code(err) != "REVIEW035" {
		t.Fatalf("files no row names are never served = %v", err)
	}
}

func TestHandlerDeactivateAndDelete(t *testing.T) {
	srv, files := server(t)
	_, in := zip(t, files, "2.0.0", 500)
	var reg struct {
		Data Release `json:"data"`
	}
	if err := json.NewDecoder(do(t, srv, itAdmin, "ADMIN", http.MethodPost, "/admin/desktop-releases", in).Body).Decode(&reg); err != nil {
		t.Fatal(err)
	}
	id := reg.Data.ReleaseID
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/admin/desktop-releases/" + id + "/deactivate"},
		{http.MethodDelete, "/admin/desktop-releases/" + id},
	} {
		if got := do(t, srv, itMember, "USER", c.method, c.path, nil).StatusCode; got != http.StatusForbidden {
			t.Fatalf("%s %s as a member = %d", c.method, c.path, got)
		}
		if got := do(t, srv, "", "", c.method, c.path, nil).StatusCode; got != http.StatusUnauthorized {
			t.Fatalf("%s %s signed out = %d", c.method, c.path, got)
		}
	}
	if got := do(t, srv, itAdmin, "ADMIN", http.MethodDelete, "/admin/desktop-releases/"+id, nil).StatusCode; got != http.StatusConflict {
		t.Fatalf("delete active = %d", got)
	}
	if got := do(t, srv, itAdmin, "ADMIN", http.MethodPost, "/admin/desktop-releases/"+id+"/deactivate", nil).StatusCode; got != http.StatusOK {
		t.Fatalf("deactivate = %d", got)
	}
	for _, p := range []string{"/desktop-releases/latest", "/desktop-releases/latest/file"} {
		if got := do(t, srv, itMember, "USER", http.MethodGet, p, nil).StatusCode; got != http.StatusNotFound {
			t.Fatalf("%s after turning off = %d", p, got)
		}
	}
	var gone struct {
		Data Removed `json:"data"`
	}
	resp := do(t, srv, itAdmin, "ADMIN", http.MethodDelete, "/admin/desktop-releases/"+id, nil)
	if err := json.NewDecoder(resp.Body).Decode(&gone); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("delete = %d %v", resp.StatusCode, err)
	}
	if gone.Data.ReleaseID != id || gone.Data.Version != "2.0.0" || gone.Data.FilesRemovedYn != "Y" || gone.Data.Warning != nil {
		t.Fatalf("delete answer = %+v", gone.Data)
	}
	if _, _, err := files.Open(context.Background(), ObjectKey("2.0.0")); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatalf("file after delete = %v", err)
	}
	if got := do(t, srv, itAdmin, "ADMIN", http.MethodDelete, "/admin/desktop-releases/"+id, nil).StatusCode; got != http.StatusNotFound {
		t.Fatalf("delete twice = %d", got)
	}
}
