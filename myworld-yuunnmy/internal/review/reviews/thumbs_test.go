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
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/writer"
)

/* countingThumbs counts how many thumbnails were really made. */
type countingThumbs struct {
	maker Thumbnailer
	made  atomic.Int32
}

func (c *countingThumbs) Make(ctx context.Context, ct string, data []byte) (thumb.Images, error) {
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
	_, first, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, a.PhotoID, thumb.Thumb)
	if err != nil {
		t.Fatal(err)
	}
	if w, hh := jpegSize(t, first); w != 640 || hh != 480 {
		t.Fatalf("thumb = %dx%d", w, hh)
	}
	key := "reviews/" + r.ReviewID + "/" + a.PhotoID
	if stored, err := e.files.Get(ctx, SizeKey(key, thumb.Thumb)); err != nil || !bytes.Equal(stored, first) {
		t.Fatalf("the thumbnail must be kept next to the original: %v", err)
	}
	_, second, err := e.svc.PhotoSized(ctx, admin, r.ReviewID, a.PhotoID, thumb.Thumb)
	if err != nil || !bytes.Equal(second, first) || e.thumbs.made.Load() != 1 {
		t.Fatalf("the second view must use the kept thumbnail: made %d, %v", e.thumbs.made.Load(), err)
	}
	if _, orig, _ := e.svc.PhotoData(ctx, owner, r.ReviewID, a.PhotoID); bytes.Equal(orig, first) {
		t.Fatal("the original must stay as uploaded")
	}

	/* A HEIC goes through the tool (a fake here) and comes back a JPEG. */
	if _, b, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, h.PhotoID, thumb.Thumb); err != nil {
		t.Fatal(err)
	} else if w, hh := jpegSize(t, b); w != 640 || hh != 512 {
		t.Fatalf("heic thumb = %dx%d", w, hh)
	}

	if err := e.svc.DeletePhoto(ctx, owner, r.ReviewID, a.PhotoID); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{key, SizeKey(key, thumb.Thumb), SizeKey(key, thumb.Preview)} {
		if _, err := e.files.Get(ctx, k); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s must be gone with the photo: %v", k, err)
		}
	}
	if _, _, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, a.PhotoID, thumb.Thumb); code(t, err) != "REVIEW010" {
		t.Fatal("a deleted photo has no thumbnail")
	}
}

func TestPreviewIsKeptBesideTheThumbFromOneMake(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", madeUpJPEG(3200, 2400)), part("b.jpg", madeUpJPEG(1000, 750))))
	if err != nil {
		t.Fatal(err)
	}
	a, small := ps[0], ps[1]
	key := "reviews/" + r.ReviewID + "/" + a.PhotoID
	if got := SizeKey(key, thumb.Preview); got != key+".preview.jpg" {
		t.Fatalf("preview key = %s", got)
	}
	_, preview, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, a.PhotoID, thumb.Preview)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := jpegSize(t, preview); w != 1280 || h != 960 {
		t.Fatalf("preview = %dx%d", w, h)
	}
	/* The same make kept the thumb too, so neither size is made again. */
	stored, err := e.files.Get(ctx, SizeKey(key, thumb.Thumb))
	if err != nil {
		t.Fatalf("the thumb must be kept with the preview: %v", err)
	}
	_, th, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, a.PhotoID, thumb.Thumb)
	if err != nil || !bytes.Equal(th, stored) {
		t.Fatalf("thumb must come from the store: %v", err)
	}
	if w, h := jpegSize(t, th); w != 640 || h != 480 {
		t.Fatalf("thumb = %dx%d", w, h)
	}
	_, again, err := e.svc.PhotoSized(ctx, admin, r.ReviewID, a.PhotoID, thumb.Preview)
	if err != nil || !bytes.Equal(again, preview) || e.thumbs.made.Load() != 1 {
		t.Fatalf("the second view must use the kept preview: made %d, %v", e.thumbs.made.Load(), err)
	}

	/* A photo smaller than 1280 keeps its size. */
	if _, b, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, small.PhotoID, thumb.Preview); err != nil {
		t.Fatal(err)
	} else if w, h := jpegSize(t, b); w != 1000 || h != 750 {
		t.Fatalf("small preview = %dx%d", w, h)
	}

	if err := e.svc.DeletePhoto(ctx, owner, r.ReviewID, a.PhotoID); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{key, SizeKey(key, thumb.Thumb), SizeKey(key, thumb.Preview)} {
		if _, err := e.files.Get(ctx, k); !errors.Is(err, objectstore.ErrNotFound) {
			t.Fatalf("%s must be gone with the photo: %v", k, err)
		}
	}
}

func TestAKeptThumbIsNotRewrittenByAPreview(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	ps, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("a.jpg", madeUpJPEG(1600, 1200))))
	if err != nil {
		t.Fatal(err)
	}
	/* A thumb kept before previews existed: its bytes stay, as browsers keep it for a year. */
	key := SizeKey("reviews/"+r.ReviewID+"/"+ps[0].PhotoID, thumb.Thumb)
	old := madeUpJPEG(640, 480)
	if err := e.files.Put(ctx, key, "image/jpeg", old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, ps[0].PhotoID, thumb.Preview); err != nil {
		t.Fatal(err)
	}
	if b, err := e.files.Get(ctx, key); err != nil || !bytes.Equal(b, old) {
		t.Fatalf("the kept thumb must stay as it was: %v", err)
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
	if _, _, err := e.svc.PhotoSized(ctx, stranger, r.ReviewID, ps[0].PhotoID, thumb.Thumb); code(t, err) != "REVIEW009" {
		t.Fatal("a stranger must not see the thumbnail")
	}
	/* The upload check reads only the first bytes; a file that does not decode answers 422. */
	if _, _, err := e.svc.PhotoSized(ctx, owner, r.ReviewID, ps[0].PhotoID, thumb.Thumb); code(t, err) != "REVIEW022" {
		t.Fatal("a broken photo must answer REVIEW022")
	}
	if _, err := e.files.Get(ctx, SizeKey("reviews/"+r.ReviewID+"/"+ps[0].PhotoID, thumb.Thumb)); !errors.Is(err, objectstore.ErrNotFound) {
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
	if rec := get(owner.ID, "?size=preview"); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" ||
		rec.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Disposition"), "01_a_preview.jpg") {
		t.Fatalf("preview = %d %v", rec.Code, rec.Header())
	} else if w, h := jpegSize(t, rec.Body.Bytes()); w != 800 || h != 600 {
		t.Fatalf("preview of an 800x600 = %dx%d", w, h)
	}
	for _, q := range []string{"?size=big", "?size=THUMB", "?size=PREVIEW", "?size=original", "?size="} {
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

func TestWriterLooksAtThePreviewOfEachPhoto(t *testing.T) {
	e := newEnv(t)
	r := create(t, e, "N")
	ctx := context.Background()
	if _, err := e.svc.AddPhotos(ctx, owner, r.ReviewID, files(part("front.jpg", madeUpJPEG(2000, 1500)), part("broken.jpg", jpegBytes))); err != nil {
		t.Fatal(err)
	}
	e.gen.draft = `{"title":"t","blocks":[{"type":"image","file":"01_front.jpg"},{"type":"image","file":"02_broken.jpg"}]}`
	if _, err := e.svc.StartDraft(ctx, owner, r.ReviewID); err != nil {
		t.Fatal(err)
	}
	e.svc.Wait()
	w := e.gen.first(writer.FeatureWrite)
	if len(w.Images) != 1 || w.Images[0].Label != "사진 1 (파일 이름 01_front.jpg)" {
		t.Fatalf("images = %d %+v", len(w.Images), w.Images)
	}
	if wd, h := jpegSize(t, w.Images[0].JPEG); wd != 1280 || h != 960 {
		t.Fatalf("the writer must get the 1280px preview, got %dx%d", wd, h)
	}
	if !strings.Contains(w.Prompt, "2 (파일 이름 02_broken.jpg) (이미지 없음, 이름·설명만)") {
		t.Fatalf("prompt:\n%s", w.Prompt)
	}
	key := e.store.photos[r.ReviewID][0].ObjectKey
	if _, err := e.files.Get(ctx, SizeKey(key, thumb.Preview)); err != nil {
		t.Fatalf("the preview must be kept for the screen too: %v", err)
	}
	d, _ := e.svc.Draft(ctx, owner, r.ReviewID, 1)
	if d.Report.Images.Sent != 1 || d.Report.Images.Total != 2 || d.Report.Web.Note != "위치가 없어 웹 검색 안 함" {
		t.Fatalf("report = %+v", d.Report)
	}
}
