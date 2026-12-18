/*
Package thumb makes the smaller JPEGs a screen shows for a review photo, one per entry of Sizes,
all from one decode. JPEG, PNG and WebP are
decoded in Go; HEIC is first turned into a JPEG by the libheif tool in its own process
(heif.go), because Go has no solid HEIC decoder. The original is never changed: the desktop app
exports it as uploaded.
*/
package thumb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// The sizes a photo is served in besides its original.
const (
	// Thumb is the small square in lists and the editor.
	Thumb = "thumb"
	// Preview is the draft preview, sharp on a retina desktop.
	Preview = "preview"
)

/*
Sizes is the one table of sizes: the longest side of each in pixels. A smaller photo keeps its
size. Every size is made from the same decode, so a HEIC goes through the tool once for all.
*/
var Sizes = map[string]int{Thumb: 640, Preview: 1280}

// Images is a photo's JPEG in each size, keyed by the names in Sizes.
type Images map[string][]byte

// Bounds of what may be decoded to make the sizes.
const (
	// Quality is the JPEG quality of every size.
	Quality = 80
	// MaxPixels refuses a photo whose header claims more pixels, before any decoding.
	MaxPixels = 50_000_000
	/* maxDecoded bounds the decoded image in bytes: a 16-bit PNG takes twice the room of an 8-bit one. */
	maxDecoded = MaxPixels * 4
	/* Slots is how many photos are made at once. A 48MP photo takes about 200MB decoded while its sizes
	are made; the scaled copies add about 6MB. */
	Slots = 2
)

// ErrCannotMake wraps every reason a photo gives no thumbnail: a broken or unknown file, too many
// pixels, or a HEIC the tool could not convert in time. The caller answers 422.
var ErrCannotMake = errors.New("thumb: cannot make a thumbnail")

func cannot(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrCannotMake}, a...)...)
}

// HEIF turns a HEIC file into a JPEG of the same size, its rotation already applied.
// *HeifConvert is the real one.
type HEIF interface {
	ToJPEG(ctx context.Context, heic []byte) ([]byte, error)
}

// Maker makes the sizes of photos, at most Slots photos at a time.
type Maker struct {
	heif HEIF
	slot chan struct{}
}

func New(heif HEIF) *Maker { return &Maker{heif: heif, slot: make(chan struct{}, Slots)} }

/*
Make returns every size of a photo whose type was checked at upload (image/jpeg, image/png,
image/webp, image/heic), each scaled from the decoded original. Only a cancelled ctx returns an
error that is not ErrCannotMake.
*/
func (m *Maker) Make(ctx context.Context, contentType string, data []byte) (Images, error) {
	select {
	case m.slot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-m.slot }()

	orientation := 1
	switch contentType {
	case "image/jpeg":
		orientation = Orientation(data)
	case "image/heic":
		w, h, ok := heicSize(data)
		if !ok {
			return nil, cannot("heic without ispe")
		}
		if w <= 0 || h <= 0 || w*h > MaxPixels {
			return nil, cannot("heic of %dx%d pixels", w, h)
		}
		j, err := m.heif.ToJPEG(ctx, data)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, cannot("heic: %v", err)
		}
		data = j
	case "image/png", "image/webp":
	default:
		return nil, cannot("type %q", contentType)
	}
	img, err := decode(data)
	if err != nil {
		return nil, err
	}
	out := make(Images, len(Sizes))
	for name, edge := range Sizes {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, Orient(scale(img, edge), orientation), &jpeg.Options{Quality: Quality}); err != nil {
			return nil, cannot("encode: %v", err)
		}
		out[name] = b.Bytes()
	}
	return out, nil
}

/* decode reads the header first and refuses a pixel bomb before it takes any memory. */
func decode(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, cannot("header: %v", err)
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if cfg.Width <= 0 || cfg.Height <= 0 || pixels > MaxPixels || pixels*bytesPerPixel(cfg.ColorModel) > maxDecoded {
		return nil, cannot("%dx%d pixels", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, cannot("decode: %v", err)
	}
	return img, nil
}

func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	case color.Gray16Model:
		return 2
	}
	return 4
}

/*
scale fits the image in edge pixels on its longest side with Catmull-Rom, never enlarging it.
Transparent parts turn white, as JPEG has no alpha.
*/
func scale(src image.Image, edge int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > edge {
		w = max(1, (w*edge+long/2)/long)
		h = max(1, (h*edge+long/2)/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}
