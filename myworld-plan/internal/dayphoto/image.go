package dayphoto

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"

	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

// Upload limits.
const (
	MaxBytes     = 10 << 20
	MaxMegabytes = MaxBytes >> 20
	// MaxPixels bounds the decoded size: a small PNG can still expand to a huge bitmap.
	MaxPixels = 40_000_000
	// ThumbnailSide is the longest side of the calendar-cell thumbnail.
	ThumbnailSide    = 400
	thumbnailQuality = 80
	// ThumbnailType is the content type of every thumbnail.
	ThumbnailType = "image/jpeg"
)

/* Accepted types, by the bytes the file starts with, never by the name or the client's header. */
var accepted = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// Image is a checked upload: its type, display size (EXIF rotation applied) and thumbnail.
type Image struct {
	Data        []byte
	ContentType string
	Width       int
	Height      int
	Thumbnail   []byte
}

// decodeSlot lets one full decode run at a time, so concurrent uploads cannot multiply the
// bitmap memory past the pod limit.
var decodeSlot = make(chan struct{}, 1)

// Check refuses a missing file (PLAN046), one over MaxBytes (PLAN047), a type other than JPEG,
// PNG or WebP (PLAN048), one that does not decode (PLAN049) and one over MaxPixels (PLAN050).
// What it does not refuse comes back with its thumbnail.
func Check(data []byte) (Image, error) {
	if len(data) == 0 {
		return Image{}, planerr.New(planerr.DayPhotoFileRequired)
	}
	if len(data) > MaxBytes {
		return Image{}, planerr.New(planerr.DayPhotoTooLarge, MaxMegabytes)
	}
	ct := http.DetectContentType(data)
	if !accepted[ct] {
		return Image{}, planerr.New(planerr.DayPhotoTypeInvalid)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return Image{}, planerr.New(planerr.DayPhotoUnreadable)
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return Image{}, planerr.New(planerr.DayPhotoTooManyPixels, MaxPixels/10_000)
	}
	decodeSlot <- struct{}{}
	src, _, err := image.Decode(bytes.NewReader(data))
	var thumb *image.RGBA
	if err == nil {
		thumb = shrink(src, ThumbnailSide)
	}
	<-decodeSlot
	if err != nil {
		return Image{}, planerr.New(planerr.DayPhotoUnreadable)
	}
	w, h := cfg.Width, cfg.Height
	if ct == "image/jpeg" {
		o := orientation(data)
		thumb = orient(thumb, o)
		if o >= 5 {
			w, h = h, w
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, thumb, &jpeg.Options{Quality: thumbnailQuality}); err != nil {
		return Image{}, err
	}
	return Image{Data: data, ContentType: ct, Width: w, Height: h, Thumbnail: out.Bytes()}, nil
}

/*
 * shrink scales src so its longest side is at most side, averaging each block of source pixels
 * (a box filter: sharp enough for a cell, no ringing). Transparent pixels land on white, since
 * the thumbnail is a JPEG.
 */
func shrink(src image.Image, side int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dw, dh := sw, sh
	if sw > side || sh > side {
		if sw >= sh {
			dw, dh = side, max(1, (sh*side+sw/2)/sw)
		} else {
			dw, dh = max(1, (sw*side+sh/2)/sh), side
		}
	}
	px := pixelReader(src)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for dy := 0; dy < dh; dy++ {
		y0, y1 := b.Min.Y+dy*sh/dh, b.Min.Y+max((dy+1)*sh/dh, dy*sh/dh+1)
		for dx := 0; dx < dw; dx++ {
			x0, x1 := b.Min.X+dx*sw/dw, b.Min.X+max((dx+1)*sw/dw, dx*sw/dw+1)
			var r, g, bl, n uint64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					pr, pg, pb := px(x, y)
					r, g, bl, n = r+uint64(pr), g+uint64(pg), bl+uint64(pb), n+1
				}
			}
			i := dst.PixOffset(dx, dy)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(r/n), uint8(g/n), uint8(bl/n), 0xff
		}
	}
	return dst
}

/* pixelReader returns 8-bit RGB on white, with fast paths for what the decoders produce. */
func pixelReader(src image.Image) func(x, y int) (uint8, uint8, uint8) {
	switch m := src.(type) {
	case *image.YCbCr:
		return func(x, y int) (uint8, uint8, uint8) {
			yi, ci := m.YOffset(x, y), m.COffset(x, y)
			return color.YCbCrToRGB(m.Y[yi], m.Cb[ci], m.Cr[ci])
		}
	case *image.NRGBA:
		return func(x, y int) (uint8, uint8, uint8) {
			i := m.PixOffset(x, y)
			a := uint32(m.Pix[i+3])
			on := func(c uint8) uint8 { return uint8((uint32(c)*a + 255*(255-a)) / 255) }
			return on(m.Pix[i]), on(m.Pix[i+1]), on(m.Pix[i+2])
		}
	case *image.Gray:
		return func(x, y int) (uint8, uint8, uint8) {
			v := m.Pix[m.PixOffset(x, y)]
			return v, v, v
		}
	}
	return func(x, y int) (uint8, uint8, uint8) {
		r, g, b, a := src.At(x, y).RGBA()
		white := 0xffff - a
		return uint8((r + white) >> 8), uint8((g + white) >> 8), uint8((b + white) >> 8)
	}
}

/*
 * orientation reads the EXIF Orientation tag (1..8) of a JPEG; 1 when there is none. Phones
 * store the sensor's pixels and say in this tag how to turn them.
 */
func orientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return 1
		}
		marker := data[i+1]
		size := int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xDA || size < 2 || i+2+size > len(data) {
			return 1
		}
		seg := data[i+4 : i+2+size]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return exifOrientation(seg[6:])
		}
		i += 2 + size
	}
	return 1
}

func exifOrientation(tiff []byte) int {
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	ifd := int(bo.Uint32(tiff[4:]))
	if ifd+2 > len(tiff) {
		return 1
	}
	n := int(bo.Uint16(tiff[ifd:]))
	for e := 0; e < n; e++ {
		p := ifd + 2 + e*12
		if p+12 > len(tiff) {
			return 1
		}
		if bo.Uint16(tiff[p:]) == 0x0112 {
			if v := int(bo.Uint16(tiff[p+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

/* orient turns m upright for EXIF orientation o (2..8 mirror and/or rotate; 1 is upright). */
func orient(m *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return m
	}
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			copy(dst.Pix[dst.PixOffset(nx, ny):dst.PixOffset(nx, ny)+4], m.Pix[m.PixOffset(x, y):m.PixOffset(x, y)+4])
		}
	}
	return dst
}
