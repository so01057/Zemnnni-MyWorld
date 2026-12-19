package sponsors

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
)

/* memStore keeps sponsors in memory with the repository's rules: names are unique, a negative order goes last. */
type memStore struct {
	mu sync.Mutex
	xs map[string]*Sponsor
}

func (m *memStore) List(_ context.Context, activeOnly bool) ([]Sponsor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Sponsor
	for _, x := range m.xs {
		if !activeOnly || x.ActiveYn == "Y" {
			out = append(out, *x)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ActiveYn != out[j].ActiveYn {
			return out[i].ActiveYn == "Y"
		}
		return out[i].SortOrder < out[j].SortOrder
	})
	return out, nil
}

func (m *memStore) Get(_ context.Context, id string) (*Sponsor, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if x := m.xs[id]; x != nil {
		c := *x
		return &c, nil
	}
	return nil, nil
}

func (m *memStore) taken(x Sponsor) bool {
	for _, y := range m.xs {
		if y.Name == x.Name && y.SponsorID != x.SponsorID {
			return true
		}
	}
	return false
}

func (m *memStore) Create(_ context.Context, x Sponsor, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.taken(x) {
		return errDuplicate
	}
	if x.SortOrder < 0 {
		x.SortOrder = len(m.xs) + 1
	}
	m.xs[x.SponsorID] = &x
	return nil
}

func (m *memStore) Update(_ context.Context, x Sponsor, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.taken(x) {
		return errDuplicate
	}
	m.xs[x.SponsorID] = &x
	return nil
}

func (m *memStore) SetBanner(_ context.Context, id string, key, ct *string, size *int64, _ string) (*string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	x := m.xs[id]
	if x == nil {
		return nil, ErrNotFound
	}
	old := x.BannerObjectKey
	x.BannerObjectKey, x.BannerContentType, x.BannerSize = key, ct, size
	return old, nil
}

func str(s string) *string { return &s }

func code(t *testing.T, err error) string {
	t.Helper()
	var re *response.Error
	if !errors.As(err, &re) {
		t.Fatalf("err = %v, want a response error", err)
	}
	return re.Code
}

/* Made-up image headers, enough for DetectBanner; nothing real. */
var (
	png  = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, bytes.Repeat([]byte{1}, 16)...)
	jpg  = append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{2}, 16)...)
	gif  = append([]byte("GIF89a"), bytes.Repeat([]byte{3}, 16)...)
	webp = append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), bytes.Repeat([]byte{4}, 16)...)
	heic = append([]byte("\x00\x00\x00\x18ftypheic"), bytes.Repeat([]byte{5}, 16)...)
)

func newService(t *testing.T) (*Service, *memStore, objectstore.Store) {
	store := &memStore{xs: map[string]*Sponsor{
		"seed-1": {SponsorID: "seed-1", Name: "데일리뷰", SortOrder: 1, ActiveYn: "Y"},
		"seed-2": {SponsorID: "seed-2", Name: "강남맛집", SortOrder: 2, ActiveYn: "Y"},
	}}
	files := objectstore.NewLocal(t.TempDir())
	return NewService(store, files, "/api/v1/yuunnmy/review/"), store, files
}

func TestDetectBanner(t *testing.T) {
	for want, b := range map[string][]byte{"image/png": png, "image/jpeg": jpg, "image/gif": gif, "image/webp": webp} {
		if got, ok := DetectBanner(b); !ok || got != want {
			t.Fatalf("DetectBanner = %s %v, want %s", got, ok, want)
		}
	}
	for _, b := range [][]byte{heic, []byte("<svg/>"), []byte("GIF8"), nil} {
		if _, ok := DetectBanner(b); ok {
			t.Fatalf("DetectBanner(%q) must refuse", b)
		}
	}
}

func TestValidLink(t *testing.T) {
	for _, s := range []string{"https://example.test/s", "http://example.test/?a=1&b=2"} {
		if !ValidLink(s) {
			t.Fatalf("%s must be a link", s)
		}
	}
	for _, s := range []string{"javascript:alert(1)", "example.test", "ftp://example.test", "https://", "https://example.test/a b",
		"https://example.test/\"x", "https://example.test/\n", "https://example.test/" + strings.Repeat("a", MaxLink)} {
		if ValidLink(s) {
			t.Fatalf("%q must not be a link", s)
		}
	}
}

func TestCreateAndUpdate(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	if _, err := svc.Create(ctx, Input{Name: str(" "), LinkURL: str("javascript:x"), SponsorText: str(strings.Repeat("가", MaxSponsorText+1)),
		ActiveYn: str("maybe"), SortOrder: new(int)}, "admin"); code(t, err) != "COMMON400" {
		t.Fatal("bad input must be 400")
	}
	if _, err := svc.Create(ctx, Input{Name: str("데일리뷰")}, "admin"); code(t, err) != "REVIEW039" {
		t.Fatal("a taken name must be 409 REVIEW039")
	}
	x, err := svc.Create(ctx, Input{Name: str("  지어낸   협찬 "), LinkURL: str(" https://example.test/s ")}, "admin")
	if err != nil || x.Name != "지어낸 협찬" || *x.LinkURL != "https://example.test/s" || x.SponsorText != nil || x.SortOrder != 3 ||
		x.ActiveYn != "Y" || x.BannerURL != nil {
		t.Fatalf("create = %+v %v", x, err)
	}
	x, err = svc.Update(ctx, x.SponsorID, Input{LinkURL: str(""), SponsorText: str("지어낸 문구"), ActiveYn: str("n")}, "admin")
	if err != nil || x.LinkURL != nil || *x.SponsorText != "지어낸 문구" || x.ActiveYn != "N" || x.Name != "지어낸 협찬" {
		t.Fatalf("update = %+v %v", x, err)
	}
	if _, err := svc.Update(ctx, "none", Input{}, "admin"); code(t, err) != "REVIEW036" {
		t.Fatal("an unknown sponsor must be 404 REVIEW036")
	}
	if _, err := svc.Update(ctx, x.SponsorID, Input{Name: str("강남맛집")}, "admin"); code(t, err) != "REVIEW039" {
		t.Fatal("renaming to a taken name must be 409 REVIEW039")
	}
	cs, _ := svc.Choices(ctx)
	if len(cs) != 2 || cs[0].Name != "데일리뷰" || cs[1].Name != "강남맛집" {
		t.Fatalf("choices are the active ones in order: %+v", cs)
	}
	all, _ := svc.List(ctx)
	if len(all) != 3 || all[2].SponsorID != x.SponsorID {
		t.Fatalf("list = %+v", all)
	}
}

func TestBannerUploadChecksTypeAndSize(t *testing.T) {
	svc, store, files := newService(t)
	ctx := context.Background()
	for name, b := range map[string][]byte{"heic": heic, "svg": []byte("<svg/>")} {
		if _, err := svc.UploadBanner(ctx, "seed-1", bytes.NewReader(b), "admin"); code(t, err) != "REVIEW037" {
			t.Fatalf("%s must be 400 REVIEW037", name)
		}
	}
	big := append(append([]byte{}, png...), bytes.Repeat([]byte{0}, MaxBannerBytes)...)
	if _, err := svc.UploadBanner(ctx, "seed-1", bytes.NewReader(big), "admin"); code(t, err) != "REVIEW038" {
		t.Fatal("over 2MB must be 413 REVIEW038")
	}
	if _, err := svc.UploadBanner(ctx, "none", bytes.NewReader(png), "admin"); code(t, err) != "REVIEW036" {
		t.Fatal("an unknown sponsor must be 404")
	}
	if store.xs["seed-1"].BannerObjectKey != nil {
		t.Fatal("a refused banner stores nothing")
	}
	x, err := svc.UploadBanner(ctx, "seed-1", bytes.NewReader(png), "admin")
	if err != nil || x.BannerURL == nil || *x.BannerURL != "/api/v1/yuunnmy/review/sponsors/seed-1/banner" || *x.BannerContentType != "image/png" ||
		*x.BannerSize != int64(len(png)) {
		t.Fatalf("upload = %+v %v", x, err)
	}
	first := *store.xs["seed-1"].BannerObjectKey
	if !strings.HasPrefix(first, "sponsors/seed-1/banner-") || len(first) != len("sponsors/seed-1/banner-")+26 {
		t.Fatalf("key = %s", first)
	}
	if _, err := svc.UploadBanner(ctx, "seed-1", bytes.NewReader(gif), "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Get(ctx, first); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatal("a replaced banner's file must go")
	}
	b, err := svc.OpenBanner(ctx, "seed-1")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(b.Body)
	_ = b.Body.Close()
	if b.FileName != "00_협찬배너.gif" || b.ContentType != "image/gif" || !bytes.Equal(data, gif) {
		t.Fatalf("banner = %+v", b)
	}
	second := *store.xs["seed-1"].BannerObjectKey
	if _, err := svc.DeleteBanner(ctx, "seed-1", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Get(ctx, second); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatal("a deleted banner's file must go")
	}
	if _, err := svc.OpenBanner(ctx, "seed-1"); code(t, err) != "REVIEW040" {
		t.Fatal("no banner must be 404 REVIEW040")
	}
}

type members map[string]bool

func (m members) IsMember(_ context.Context, id string) (bool, error) { return m[id], nil }

func TestRoutesNeedAMemberOrAnAdmin(t *testing.T) {
	svc, _, _ := newService(t)
	if _, err := svc.UploadBanner(context.Background(), "seed-1", bytes.NewReader(png), "admin"); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	NewHandler(svc, members{"member": true, "admin": true}).Routes(router)
	srv := authheader.Optional(router)
	call := func(user, role, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, body)
		if user != "" {
			req.Header.Set(authheader.HeaderUserID, user)
			req.Header.Set(authheader.HeaderUserRole, role)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/admin/sponsors"}, {http.MethodPost, "/admin/sponsors"}, {http.MethodPatch, "/admin/sponsors/seed-1"},
		{http.MethodPut, "/admin/sponsors/seed-1/banner"}, {http.MethodDelete, "/admin/sponsors/seed-1/banner"},
	} {
		if rec := call("member", "USER", c.method, c.path, strings.NewReader(`{}`), "application/json"); rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s as a member = %d, want 403", c.method, c.path, rec.Code)
		}
	}
	if rec := call("stranger", "USER", http.MethodGet, "/sponsors", nil, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("a non-member listing = %d, want 403", rec.Code)
	}
	if rec := call("", "", http.MethodGet, "/sponsors", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d, want 401", rec.Code)
	}
	rec := call("member", "USER", http.MethodGet, "/sponsors", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bannerUrl":"/api/v1/yuunnmy/review/sponsors/seed-1/banner"`) {
		t.Fatalf("choices = %d %s", rec.Code, rec.Body)
	}
	rec = call("member", "USER", http.MethodGet, "/sponsors/seed-1/banner", nil, "")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), png) || rec.Header().Get("Content-Type") != "image/png" ||
		rec.Header().Get("Cache-Control") != "private, max-age=300" || rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "00_%ED%98%91%EC%B0%AC%EB%B0%B0%EB%84%88.png") {
		t.Fatalf("banner = %d %v", rec.Code, rec.Header())
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("note", "skipped")
	fw, _ := mw.CreateFormFile("file", "banner.webp")
	_, _ = fw.Write(webp)
	_ = mw.Close()
	rec = call("admin", "ADMIN", http.MethodPut, "/admin/sponsors/seed-2/banner", &body, mw.FormDataContentType())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bannerContentType":"image/webp"`) {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	rec = call("admin", "ADMIN", http.MethodPut, "/admin/sponsors/seed-2/banner", strings.NewReader(`{}`), "application/json")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a JSON banner = %d, want 400", rec.Code)
	}
}
