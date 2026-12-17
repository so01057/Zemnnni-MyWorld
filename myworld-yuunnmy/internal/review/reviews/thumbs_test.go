package reviews

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
)

/* countingThumbs counts how many thumbnails were really made. */
type countingThumbs struct {
	maker Thumbnailer
	made  atomic.Int32
}

func (c *countingThumbs) Make(ctx context.Context, ct string, data []byte) ([]byte, error) {
	c.made.Add(1)
	return c.maker.Make(ctx, ct, data)
}

/* fakeHEIF stands in for heif-convert: it answers a made-up 1000x800 JPEG for any input. */
type fakeHEIF struct{}

func (fakeHEIF) ToJPEG(context.Context, []byte) ([]byte, error) { return madeUpJPEG(1000, 800), nil }

/* madeUpJPEG is a flat grey picture, nothing real. */
func madeUpJPEG(w, h int) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 128
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func jpegSize(t *testing.T, b []byte) (int, int) {
	t.Helper()
	cfg, f, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || f != "jpeg" {
		t.Fatalf("not a JPEG: %v %s", err, f)
	}
	return cfg.Width, cfg.Height
}

func TestThumbIsMadeOnceKeptAndDeletedWithThePhoto(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", madeUpJPEG(1600, 1200)), part("b.heic", heicBytes)))
	if err != nil {
		t.Fatal(err)
	}
	a, h := ps[0], ps[1]
	_, first, err := e.svc.PhotoThumb(ctx, owner, r.ReviewID, a.PhotoID)
	if err != nil {
		t.Fatal(err)
	}
	if w, hh := jpegSize(t, first); w != 640 || hh != 480 {
		t.Fatalf("thumb = %dx%d", w, hh)
	}
	key := "reviews/" + r.ReviewID + "/" + a.PhotoID
	if stored, err := e.files.Get(ctx, ThumbKey(key)); err != nil || !bytes.Equal(stored, first) {
		t.Fatalf("the thumbnail must be kept next to the original: %v", err)
	}
	_, second, err := e.svc.PhotoThumb(ctx, admin, r.ReviewID, a.PhotoID)
	if err != nil || !bytes.Equal(second, first) || e.thumbs.made.Load() != 1 {
		t.Fatalf("the second view must use the kept thumbnail: made %d, %v", e.thumbs.made.Load(), err)
	}
	if _, orig, _ := e.svc.PhotoData(ctx, owner, r.ReviewID, a.PhotoID); bytes.Equal(orig, first) {
		t.Fatal("the original must stay as uploaded")
	}

	/* A HEIC goes through the tool (a fake here) and comes back a JPEG. */
	if _, b, err := e.svc.PhotoThumb(ctx, owner, r.ReviewID, h.PhotoID); err != nil {
		t.Fatal(err)
	} else if w, hh := jpegSize(t, b); w != 640 || hh != 512 {
		t.Fatalf("heic thumb = %dx%d", w, hh)
	}

	if err := e.svc.DeletePhoto(ctx, owner, r.ReviewID, a.PhotoID); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{key, ThumbKey(key)} {
		if _, err := e.files.Get(ctx, k); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s must be gone with the photo: %v", k, err)
		}
	}
	if _, _, err := e.svc.PhotoThumb(ctx, owner, r.ReviewID, a.PhotoID); code(t, err) != "REVIEW010" {
		t.Fatal("a deleted photo has no thumbnail")
	}
}

func TestThumbRefusals(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("broken.jpg", jpegBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.PhotoThumb(ctx, stranger, r.ReviewID, ps[0].PhotoID); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not see the thumbnail")
	}
	/* The upload check reads only the first bytes; a file that does not decode answers 422. */
	if _, _, err := e.svc.PhotoThumb(ctx, owner, r.ReviewID, ps[0].PhotoID); code(t, err) != "REVIEW022" {
		t.Fatal("a broken photo must answer REVIEW022")
	}
	if _, err := e.files.Get(ctx, ThumbKey("reviews/"+r.ReviewID+"/"+ps[0].PhotoID)); !errors.Is(err, objectstore.ErrNotFound) {
		t.Fatal("nothing is kept for a photo that gives no thumbnail")
	}
}

func TestPhotoEndpointSizes(t *testing.T) {
	e := newEnv(t)
	rv := create(t, e, "N")
	ps, err := e.svc.AddPhotos(context.Background(), owner, rv.ReviewID, files(part("a.jpg", madeUpJPEG(800, 600))))
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	(&Handler{svc: e.svc, members: memberSet{owner.ID: true, stranger.ID: true}}).Routes(router)
	srv := authheader.Optional(router)
	get := func(user, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/reviews/"+rv.ReviewID+"/photos/"+ps[0].PhotoID+query, nil)
		req.Header.Set(authheader.HeaderUserID, user)
		req.Header.Set(authheader.HeaderUserRole, "USER")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := get(owner.ID, "?size=thumb"); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "max-age=31536000") || !strings.HasPrefix(rec.Header().Get("Cache-Control"), "private") ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Disposition"), "01_a_thumb.jpg") {
		t.Fatalf("thumb = %d %v", rec.Code, rec.Header())
	} else if w, h := jpegSize(t, rec.Body.Bytes()); w != 640 || h != 480 {
		t.Fatalf("thumb = %dx%d", w, h)
	}
	if rec := get(owner.ID, ""); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "private, max-age=300" {
		t.Fatalf("original = %d %v", rec.Code, rec.Header())
	} else if w, _ := jpegSize(t, rec.Body.Bytes()); w != 800 {
		t.Fatal("without size the original is served")
	}
	for _, q := range []string{"?size=big", "?size=THUMB", "?size="} {
		rec := get(owner.ID, q)
		want := http.StatusBadRequest
		if q == "?size=" {
			want = http.StatusOK
		}
		if rec.Code != want {
			t.Errorf("%s = %d, want %d", q, rec.Code, want)
		}
	}
	if rec := get(stranger.ID, "?size=thumb"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "REVIEW009") {
		t.Fatalf("stranger thumb = %d %s", rec.Code, rec.Body)
	}
}
