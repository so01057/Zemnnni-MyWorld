package dayphoto

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func pngOf(w, h int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = 0x80
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
}

func jpegOf(w, h int) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0x40, A: 0xff})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, nil)
	return b.Bytes()
}

/* withOrientation puts an APP1 Exif segment holding only the Orientation tag after SOI. */
func withOrientation(data []byte, o uint16) []byte {
	tiff := []byte("II*\x00\x08\x00\x00\x00")
	tiff = binary.LittleEndian.AppendUint16(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, o)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(seg)+2))
	out := append([]byte{}, data[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, data[2:]...)
}

/* bigPNGHeader is a 1x1 PNG whose IHDR claims w x h: DecodeConfig reads only the header. */
func bigPNGHeader(w, h uint32) []byte {
	b := pngOf(1, 1)
	binary.BigEndian.PutUint32(b[16:], w)
	binary.BigEndian.PutUint32(b[20:], h)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	return b
}

func size(t *testing.T, thumb []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || format != "jpeg" {
		t.Fatalf("thumbnail is not a JPEG: %v %s", err, format)
	}
	return cfg.Width, cfg.Height
}

func TestCheckRefuses(t *testing.T) {
	tooBig := append(jpegOf(8, 8), make([]byte, MaxBytes)...)
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"empty", nil, "PLAN046"},
		{"over 10MB", tooBig, "PLAN047"},
		{"gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), "PLAN048"},
		{"text", []byte("hello, not a photo"), "PLAN048"},
		{"pdf", []byte("%PDF-1.7\n"), "PLAN048"},
		{"broken jpeg", jpegOf(16, 16)[:40], "PLAN049"},
		{"over 40 megapixels", bigPNGHeader(8000, 6000), "PLAN050"},
	}
	for _, c := range cases {
		if _, err := Check(t.Context(), c.data); code(err) != c.code {
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
	if _, err := Check(t.Context(), tooBig); err == nil || err.Error() != "PLAN047: 사진은 10MB까지 올릴 수 있습니다." {
		t.Errorf("size message: %v", err)
	}
}

func TestCheckAcceptsPNGAndMakesThumbnail(t *testing.T) {
	img, err := Check(t.Context(), pngOf(1000, 500))
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/png" || img.Width != 1000 || img.Height != 500 {
		t.Fatalf("got %s %dx%d", img.ContentType, img.Width, img.Height)
	}
	if w, h := size(t, img.Thumbnail); w != 400 || h != 200 {
		t.Fatalf("thumbnail %dx%d, want 400x200", w, h)
	}
}

func TestSmallImageKeepsItsSize(t *testing.T) {
	img, err := Check(t.Context(), jpegOf(120, 90))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(t, img.Thumbnail); w != 120 || h != 90 {
		t.Fatalf("thumbnail %dx%d, want 120x90 (never enlarged)", w, h)
	}
}

func TestJPEGRotatedByEXIF(t *testing.T) {
	img, err := Check(t.Context(), withOrientation(jpegOf(600, 300), 6))
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/jpeg" || img.Width != 300 || img.Height != 600 {
		t.Fatalf("display size %dx%d, want 300x600", img.Width, img.Height)
	}
	if w, h := size(t, img.Thumbnail); w != 200 || h != 400 {
		t.Fatalf("thumbnail %dx%d, want 200x400 (turned upright)", w, h)
	}
}

func TestWebPAccepted(t *testing.T) {
	/* 1x1 lossless WebP */
	data, _ := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	img, err := Check(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if img.ContentType != "image/webp" || img.Width != 1 || img.Height != 1 {
		t.Fatalf("got %s %dx%d", img.ContentType, img.Width, img.Height)
	}
}

func TestOrientationIgnoresOtherFiles(t *testing.T) {
	if o := orientation(jpegOf(4, 4)); o != 1 {
		t.Fatalf("plain JPEG orientation %d", o)
	}
	if o := orientation([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00}); o != 1 {
		t.Fatalf("truncated segment orientation %d", o)
	}
}
