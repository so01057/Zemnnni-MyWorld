package dayphoto

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"runtime"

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
	// MaxDecodeBytes bounds the memory decoding one image may hold, by decodeCost.
	MaxDecodeBytes = 256 << 20
	// tidyDecodeBytes is the decodeCost from which the last image is cleared away first. Usual
	// uploads stay under it.
	tidyDecodeBytes = 64 << 20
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
// PNG or WebP (PLAN048), one that does not decode (PLAN049), one over MaxPixels (PLAN050) and one
// over MaxDecodeBytes (PLAN054). What it does not refuse comes back with its thumbnail. When ctx
// ends before its turn to decode, it stops waiting and returns the error of ctx.
func Check(ctx context.Context, data []byte) (Image, error) {
	ct, cfg, cost, err := inspect(data)
	if err != nil {
		return Image{}, err
	}
	thumb, err := decodeShrunk(ctx, data, cost, ThumbnailSide)
	if err != nil {
		return Image{}, err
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

// Redrawn makes the checks of Check and returns the picture as a new JPEG, upright and with its
// longest side at most side. Only the pixels are carried over: whatever else the file held (EXIF
// with the place and time it was taken, comments, profiles) stays behind.
func Redrawn(ctx context.Context, data []byte, side, quality int) ([]byte, error) {
	ct, _, cost, err := inspect(data)
	if err != nil {
		return nil, err
	}
	m, err := decodeShrunk(ctx, data, cost, side)
	if err != nil {
		return nil, err
	}
	if ct == "image/jpeg" {
		m = orient(m, orientation(data))
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, m, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

/* decodeShrunk holds decodeSlot while it decodes; the full bitmap does not outlive the call. */
func decodeShrunk(ctx context.Context, data []byte, cost int64, side int) (*image.RGBA, error) {
	select {
	case decodeSlot <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-decodeSlot }()
	/* select picks either case when both are ready */
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cost >= tidyDecodeBytes {
		runtime.GC()
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, planerr.New(planerr.DayPhotoUnreadable)
	}
	return shrink(src, side), nil
}

/*
 * inspect makes every check that needs no decoding, so a refused image is never decoded. It returns
 * the type, the stored size and the decodeCost.
 */
func inspect(data []byte) (string, image.Config, int64, error) {
	if len(data) == 0 {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoFileRequired)
	}
	if len(data) > MaxBytes {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoTooLarge, MaxMegabytes)
	}
	ct := http.DetectContentType(data)
	if !accepted[ct] {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoTypeInvalid)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoUnreadable)
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoTooManyPixels, MaxPixels/10_000)
	}
	cost, ok := decodeCost(ct, data, cfg.Width, cfg.Height)
	if !ok {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoUnreadable)
	}
	if cost > MaxDecodeBytes {
		return "", image.Config{}, 0, planerr.New(planerr.DayPhotoDecodeTooLarge)
	}
	return ct, cfg, cost, nil
}

const (
	/* decoder state, inflate window and rounding of large allocations, whatever the size */
	decodeBase = 512 << 10
	/* Huffman groups of a lossless WebP: the most x/image takes, and the size of a full one */
	webpMaxGroups  = 2600
	webpGroupBytes = 57 << 10
	/* encoders write pixels in pieces of 8 KB or more, so a file of MaxBytes has about 1,300 chunks */
	pngMaxChunks  = 4096
	pngChunkBytes = 4 << 10
	/* a usual progressive JPEG has 10 to 18 scans; any other has at most one for each component */
	jpegMaxProgressiveScans = 30
)

/*
 * decodeCost is the most memory image.Decode holds at one time for this file, read from its headers;
 * false for a file that cannot be read or that no usual program writes. It is not the sum of all
 * allocations: short-lived lists are left out (webpLossless). It follows the decoders of Go 1.26 and
 * 1.27 and golang.org/x/image; TestDecodeCostCoversRealDecode compares it with real decodes, so a
 * decoder that starts to need more fails there.
 */
func decodeCost(contentType string, data []byte, w, h int) (int64, bool) {
	var cost int64
	var ok bool
	switch contentType {
	case "image/png":
		cost, ok = pngCost(data, int64(w), int64(h))
	case "image/jpeg":
		cost, ok = jpegCost(data, int64(w), int64(h))
	case "image/webp":
		cost, ok = webpCost(data, int64(w), int64(h))
	}
	return cost + decodeBase, ok
}

func ceilDiv(a, b int64) int64 { return (a + b - 1) / b }

/* The seven Adam7 passes: x and y step, x and y offset. */
var adam7 = [7][4]int64{{8, 8, 0, 0}, {8, 8, 4, 0}, {4, 8, 0, 4}, {4, 4, 2, 0}, {2, 4, 0, 2}, {2, 2, 1, 0}, {1, 2, 0, 1}}

/*
 * pngCost: the bitmap, two rows and a buffer for each chunk; interlaced, a bitmap and two rows per
 * pass on top. Chunks count up to IEND, but only those before the pixels describe the image.
 */
func pngCost(data []byte, w, h int64) (int64, bool) {
	var depth, colorType, interlace byte
	seen, transparent, pixels := false, false, false
	chunks := int64(0)
walk:
	for i := 8; i+8 <= len(data); {
		n := int64(binary.BigEndian.Uint32(data[i:]))
		if chunks++; chunks > pngMaxChunks {
			return 0, false
		}
		switch name := string(data[i+4 : i+8]); {
		case name == "IEND":
			break walk
		case name == "IDAT":
			pixels = true
		case pixels:
		case name == "IHDR":
			if i+21 > len(data) {
				return 0, false
			}
			depth, colorType, interlace, seen = data[i+16], data[i+17], data[i+20], true
		case name == "tRNS":
			transparent = true
		}
		if n > int64(len(data)) {
			break
		}
		i += 12 + int(n)
	}
	if !seen {
		return 0, false
	}
	/* bytes per pixel in memory, samples per pixel in the file */
	pixel, samples := int64(4), int64(1)
	switch colorType {
	case 0:
		if !transparent {
			pixel = 1
		}
	case 2:
		samples = 3
	case 3:
		pixel = 1
	case 4:
		samples = 2
	case 6:
		samples = 4
	default:
		return 0, false
	}
	if depth == 16 {
		pixel *= 2
	}
	rows := func(w int64) int64 { return 2 * (1 + ceilDiv(w*samples*int64(depth), 8)) }
	cost := w*h*pixel + chunks*pngChunkBytes
	if interlace == 0 {
		return cost + rows(w), true
	}
	for _, p := range adam7 {
		if pw, ph := ceilDiv(w-p[2], p[0]), ceilDiv(h-p[3], p[1]); pw > 0 && ph > 0 {
			cost += pw*ph*pixel + rows(pw)
		}
	}
	return cost, true
}

/*
 * jpegCost: one byte per stored sample, with the size padded to whole MCUs. A progressive file
 * keeps an int32 coefficient per sample until the last scan. CMYK and RGB files are copied into a
 * 4-byte bitmap at the end. False for more scans than encoders write.
 */
func jpegCost(data []byte, w, h int64) (int64, bool) {
	sof, progressive := jpegFrame(data)
	if len(sof) < 6 {
		return 0, false
	}
	n := int(sof[5])
	if n != 1 && n != 3 && n != 4 || len(sof) < 6+3*n {
		return 0, false
	}
	maxScans := n
	if progressive {
		maxScans = jpegMaxProgressiveScans
	}
	if jpegScans(data) > maxScans {
		return 0, false
	}
	var hs, vs [4]int64
	maxH, maxV := int64(1), int64(1)
	for i := range n {
		hs[i], vs[i] = int64(sof[7+3*i]>>4), int64(sof[7+3*i]&0x0f)
		if hs[i] == 0 || vs[i] == 0 {
			return 0, false
		}
		if n == 1 {
			hs[i], vs[i] = 1, 1
		}
		maxH, maxV = max(maxH, hs[i]), max(maxV, vs[i])
	}
	mcus := ceilDiv(w, 8*maxH) * ceilDiv(h, 8*maxV)
	var samples int64
	for i := range n {
		samples += 64 * mcus * hs[i] * vs[i]
	}
	planes := samples
	/* Go 1.27 stores unusual subsampling at full size in every plane. */
	if n == 3 {
		hr, vr := maxH/hs[1], maxV/vs[1]
		usual := hs[0] == maxH && vs[0] == maxV && hs[1] == hs[2] && vs[1] == vs[2] && vr <= 2 && hr <= 4
		if !usual {
			planes = 3 * 64 * mcus * maxH * maxV
		}
	}
	cost := planes
	if progressive {
		cost += 4 * samples
	}
	if n == 4 || n == 3 && maybeRGB(data, sof) {
		cost += 4 * w * h
	}
	return cost, true
}

/*
 * jpegSegment returns the first segment at or after i: its marker, its body without the length, and
 * where it ends; false at the end of the image. It skips stray bytes, fill bytes and restart markers
 * exactly as image/jpeg does, so both read the same ones. The pixels after an SOS are such stray
 * bytes too: an 0xFF among them is followed by 0 or is a restart marker.
 */
func jpegSegment(data []byte, i int) (marker byte, body []byte, end int, ok bool) {
	for i < len(data) {
		j := bytes.IndexByte(data[i:], 0xFF)
		if j < 0 {
			return 0, nil, 0, false
		}
		for i += j; i < len(data) && data[i] == 0xFF; {
			i++
		}
		if i >= len(data) {
			return 0, nil, 0, false
		}
		marker = data[i]
		i++
		if marker == 0 || marker >= 0xD0 && marker <= 0xD7 {
			continue
		}
		if marker == 0xD9 || i+2 > len(data) {
			return 0, nil, 0, false
		}
		end = i + int(binary.BigEndian.Uint16(data[i:]))
		if end < i+2 || end > len(data) {
			return 0, nil, 0, false
		}
		return marker, data[i+2 : end], end, true
	}
	return 0, nil, 0, false
}

/* jpegFrame returns the SOF segment (without its length) and whether it is progressive. */
func jpegFrame(data []byte) ([]byte, bool) {
	for i := 2; ; {
		marker, body, end, ok := jpegSegment(data, i)
		if !ok || marker == 0xDA {
			return nil, false
		}
		if marker >= 0xC0 && marker <= 0xC2 {
			return body, marker == 0xC2
		}
		i = end
	}
}

/* jpegScans counts the scans (SOS segments) up to the end of the image. */
func jpegScans(data []byte) int {
	n := 0
	for i := 2; ; {
		marker, _, end, ok := jpegSegment(data, i)
		if !ok {
			return n
		}
		if marker == 0xDA {
			n++
		}
		i = end
	}
}

/*
 * maybeRGB reports whether image/jpeg could take three components for RGB: named R, G, B, or an
 * Adobe segment with transform 0. That segment may sit anywhere in the file, so look everywhere.
 */
func maybeRGB(data, sof []byte) bool {
	if sof[6] == 'R' && sof[9] == 'G' && sof[12] == 'B' {
		return true
	}
	mark := []byte("Adobe")
	for i := 0; ; i += len(mark) {
		j := bytes.Index(data[i:], mark)
		if j < 0 {
			return false
		}
		i += j
		if i >= 4 && data[i-4] == 0xFF && data[i-3] == 0xEE && i+11 < len(data) && data[i+11] == 0 {
			return true
		}
	}
}

/*
 * webpCost finds the image chunk; an extended file may carry its alpha in one chunk before a lossy
 * image. A file without an image chunk, such as an animation, is not one the decoder reads.
 */
func webpCost(data []byte, w, h int64) (int64, bool) {
	var alpha int64
	for i := 12; i+9 <= len(data); {
		n := int64(binary.LittleEndian.Uint32(data[i+4:]))
		if n > int64(len(data)-i-8) {
			return 0, false
		}
		switch string(data[i : i+4]) {
		case "ALPH":
			if alpha > 0 {
				return 0, false
			}
			alpha = w * h
			if data[i+8]&0x03 != 0 {
				alpha += webpLossless(w, h)
			}
		case "VP8 ":
			/* 4:2:0 planes in whole 16x16 macroblocks, 4 filter bytes for each and up to 8 per
			   column, and a copy of the compressed data (the first part is sized by a 19-bit field) */
			mbw, mbh := ceilDiv(w, 16), ceilDiv(h, 16)
			return alpha + mbw*mbh*(384+4) + 8*mbw + int64(len(data)) + 1<<19, true
		case "VP8L":
			return webpLossless(w, h), alpha == 0
		}
		i += 8 + int(n+n&1)
	}
	return 0, false
}

/*
 * webpLossless: which transforms and how many Huffman groups a lossless image uses is inside the
 * compressed stream, so this takes the most the decoder allows: a palette image at half width and
 * its 4-byte copy at full width, three tile maps (predictor, color, groups) of 4x4 pixels, and 2600
 * groups with full alphabets. The lists used while building one group are dropped before the next, so
 * they are left out.
 */
func webpLossless(w, h int64) int64 {
	tiles := ceilDiv(w, 4) * ceilDiv(h, 4)
	bitmaps := 4*w*h + 4*ceilDiv(w, 2)*h
	/* +8: the palette and the tile maps are small images with a group and scratch lists of their own */
	return bitmaps + 3*4*tiles + (min(webpMaxGroups, tiles)+8)*webpGroupBytes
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
	case image.RGBA64Image:
		/* like At below, without allocating a color for every pixel */
		return func(x, y int) (uint8, uint8, uint8) {
			c := m.RGBA64At(x, y)
			white := 0xffff - uint32(c.A)
			return uint8((uint32(c.R) + white) >> 8), uint8((uint32(c.G) + white) >> 8), uint8((uint32(c.B) + white) >> 8)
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
