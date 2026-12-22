package reviews

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

/* zipEnv is a made-up review with three photos behind the real routes. */
type zipEnv struct {
	env
	review Review
	srv    http.Handler
	data   map[string][]byte
}

func newZipEnv(t *testing.T) zipEnv {
	t.Helper()
	e := newEnv(t)
	r := create(t, e, "N")
	if _, err := e.svc.AddPhotos(context.Background(), owner, r.ReviewID,
		files(part("front.jpg", jpegBytes), part("noodle.png", pngBytes), part("side.webp", webpBytes))); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	(&Handler{svc: e.svc, members: memberSet{owner.ID: true, stranger.ID: true, admin.ID: true}}).Routes(router)
	return zipEnv{env: e, review: r, srv: authheader.Optional(router),
		data: map[string][]byte{"front": jpegBytes, "noodle": pngBytes, "side": webpBytes}}
}

func (z zipEnv) get(a Actor, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/reviews/"+z.review.ReviewID+"/photos.zip"+query, nil)
	req.Header.Set(authheader.HeaderUserID, a.ID)
	role := "USER"
	if a.Admin {
		role = "ADMIN"
	}
	req.Header.Set(authheader.HeaderUserRole, role)
	rec := httptest.NewRecorder()
	z.srv.ServeHTTP(rec, req)
	return rec
}

func (z zipEnv) draft(status string, files ...string) {
	var bs []blocks.Block
	for _, f := range files {
		typ, name, _ := strings.Cut(f, ":")
		bs = append(bs, blocks.Block{Type: typ, File: name}, blocks.Block{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"})
	}
	_, _ = z.store.SaveDraft(context.Background(), Draft{ReviewID: z.review.ReviewID, Status: status, Title: "지어낸 후기", Blocks: bs}, "test")
}

/* entries reads the zip and checks every entry is stored, not compressed. It gives "name=stem" per photo, the stem told by its bytes. */
func (z zipEnv) entries(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("zip = %d %s", rec.Code, rec.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	missing := ""
	for _, f := range zr.File {
		if f.Method != zip.Store {
			t.Fatalf("%s is compressed", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == MissingFile {
			missing = string(b)
			continue
		}
		who := "?"
		for stem, d := range z.data {
			if bytes.Equal(b, d) {
				who = stem
			}
		}
		got = append(got, f.Name+"="+who)
	}
	return strings.Join(got, ","), missing
}

func TestPhotosZipFollowsTheDraftOrder(t *testing.T) {
	z := newZipEnv(t)
	inPhotoOrder := "01_front.jpg=front,02_noodle.png=noodle,03_side.webp=side"
	if got, missing := z.entries(t, z.get(owner, "")); got != inPhotoOrder || missing != "" {
		t.Fatalf("without a draft = %s %q", got, missing)
	}

	/* Version 1: the side photo first, then a group with the front one, the side photo again; the noodle is not used. */
	z.draft(DraftDraft, "image:03_side.webp", "imageGroup:01_front.jpg", "imageStrip:03_side.webp", "image:09_gone.jpg")
	if got, _ := z.entries(t, z.get(owner, "")); got != inPhotoOrder {
		t.Fatalf("an unconfirmed draft is not used without draftVersion: %s", got)
	}
	v1 := "01_side.webp=side,02_front.jpg=front,03_noodle.png=noodle"
	if got, _ := z.entries(t, z.get(owner, "?draftVersion=1")); got != v1 {
		t.Fatalf("draft 1 = %s", got)
	}

	/* Version 2 is confirmed and uses the noodle photo only. */
	z.draft(DraftConfirmed, "image:02_noodle.png")
	if got, _ := z.entries(t, z.get(owner, "")); got != "01_noodle.png=noodle,02_front.jpg=front,03_side.webp=side" {
		t.Fatalf("confirmed draft = %s", got)
	}
	if got, _ := z.entries(t, z.get(admin, "?draftVersion=1")); got != v1 {
		t.Fatalf("admin draft 1 = %s", got)
	}
}

func TestPhotosZipNumbersGroupsByFilesAndKeepsUnusedPhotosLast(t *testing.T) {
	z := newZipEnv(t)
	bs := []blocks.Block{
		{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"},
		{Type: "imageStrip", Files: []string{"03_side.webp", "01_front.jpg"}},
		{Type: "image", File: "03_side.webp"},
	}
	if _, err := z.store.SaveDraft(context.Background(), Draft{ReviewID: z.review.ReviewID, Status: DraftConfirmed, Title: "지어낸 후기", Blocks: bs}, "test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := z.entries(t, z.get(owner, "")); got != "01_side.webp=side,02_front.jpg=front,03_noodle.png=noodle" {
		t.Fatalf("group order then the unused photo last = %s", got)
	}
}

func TestPhotosZipRefusals(t *testing.T) {
	z := newZipEnv(t)
	for _, c := range []struct {
		who   Actor
		query string
		want  int
		code  string
	}{
		{stranger, "", http.StatusNotFound, "REVIEW009"},
		{owner, "?draftVersion=9", http.StatusNotFound, "REVIEW011"},
		{owner, "?draftVersion=0", http.StatusBadRequest, "COMMON400"},
		{owner, "?draftVersion=x", http.StatusBadRequest, "COMMON400"},
	} {
		rec := z.get(c.who, c.query)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.code) || rec.Header().Get("Content-Type") == "application/zip" {
			t.Errorf("%s %s = %d %s", c.who.ID, c.query, rec.Code, rec.Body)
		}
	}
}

func TestPhotosZipHeaders(t *testing.T) {
	z := newZipEnv(t)
	rec := z.get(owner, "")
	h := rec.Header()
	if rec.Code != http.StatusOK || h.Get("Content-Type") != "application/zip" || h.Get("Cache-Control") != "private, no-store" ||
		h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Disposition") != "attachment; filename*=UTF-8''review-"+z.review.ReviewID+".zip" {
		t.Fatalf("headers = %d %v", rec.Code, h)
	}
}

func TestPhotosZipListsMissingObjects(t *testing.T) {
	z := newZipEnv(t)
	ctx := context.Background()
	front := z.store.photos[z.review.ReviewID][0]
	if err := z.files.Delete(ctx, front.ObjectKey); err != nil {
		t.Fatal(err)
	}
	z.draft(DraftConfirmed, "image:02_noodle.png")
	got, missing := z.entries(t, z.get(owner, ""))
	if got != "01_noodle.png=noodle,03_side.webp=side" || missing != "02_front.jpg\n" {
		t.Fatalf("zip = %s, missing.txt = %q", got, missing)
	}
}

/* brokenStore fails every read the way a bucket that went away does. */
type brokenStore struct{ objectstore.Store }

func (brokenStore) Open(context.Context, string) (io.ReadCloser, int64, error) {
	return nil, 0, errors.New("made-up bucket failure")
}

func TestPhotosZipBreaksTheResponseOnABucketError(t *testing.T) {
	z := newZipEnv(t)
	z.svc.files = brokenStore{z.files}
	defer func() {
		if r := recover(); r != http.ErrAbortHandler {
			t.Fatalf("recovered %v, want http.ErrAbortHandler", r)
		}
	}()
	z.get(owner, "")
	t.Fatal("a bucket error after the headers must abort the response")
}

/* An ordered dish of three photos is a lone lead photo, then a collage (T-40cq): the zip numbers them in that order. */
func TestPhotosZipNumbersASplitDishInItsSlotsOrder(t *testing.T) {
	z := newZipEnv(t)
	dish := func(file string, score int) blocks.Photo {
		return blocks.Photo{File: file, Seen: &blocks.PhotoInsight{Kind: blocks.KindFood, Menu: "가상 국수", Score: score, Confidence: 0.9, Note: file}}
	}
	p, _ := blocks.BuildPlan([]blocks.Photo{dish("01_front.jpg", 3), dish("02_noodle.png", 5), dish("03_side.webp", 4)}, []blocks.Menu{{Name: "가상 국수"}})
	if len(p.Slots) != 2 || p.Slots[0].Shape != blocks.TypeImage || p.Slots[1].Shape != blocks.TypeImageGroup {
		t.Fatalf("slots = %+v", p.Slots)
	}
	bs := []blocks.Block{{Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"}, p.Slots[0].Block(), {Type: blocks.TypeText, HTML: "<p>지어낸 글</p>"}, p.Slots[1].Block()}
	if _, err := z.store.SaveDraft(context.Background(), Draft{ReviewID: z.review.ReviewID, Status: DraftConfirmed, Title: "지어낸 후기", Blocks: bs}, "test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := z.entries(t, z.get(owner, "")); got != "01_noodle.png=noodle,02_side.webp=side,03_front.jpg=front" {
		t.Fatalf("the lead photo first, then the collage in order = %s", got)
	}
}
