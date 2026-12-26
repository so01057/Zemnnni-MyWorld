package dayphoto

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"math/bits"
	"runtime"
	"testing"
)

/*
 * The images here are made up while the test runs: one plain color, written straight in each
 * format, since the standard library cannot write interlaced PNG, progressive or CMYK JPEG, or WebP.
 */

type pngKind struct {
	depth, colorType, interlace byte
	transparent                 bool
}

func pngChunk(out []byte, name string, body []byte) []byte {
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	start := len(out)
	out = append(append(out, name...), body...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
}

/* pngHead is a PNG up to its pixels. */
func pngHead(w, h int, k pngKind) []byte {
	ihdr := binary.BigEndian.AppendUint32(nil, uint32(w))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h))
	out := pngChunk([]byte("\x89PNG\r\n\x1a\n"), "IHDR", append(ihdr, k.depth, k.colorType, 0, 0, k.interlace))
	if k.colorType == 3 {
		out = pngChunk(out, "PLTE", []byte{200, 80, 40})
	}
	if k.transparent {
		out = pngChunk(out, "tRNS", make([]byte, map[byte]int{0: 2, 2: 6, 3: 1}[k.colorType]))
	}
	return out
}

func plainPNG(w, h int, k pngKind) []byte {
	bits := int(k.depth) * map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[k.colorType]
	raw := 0
	if k.interlace == 0 {
		raw = h * (1 + (w*bits+7)/8)
	} else {
		for y := 0; y < h; y++ {
			/* the passes that have a row here, by where the row falls in the 8x8 pattern */
			for _, p := range adam7 {
				dx, dy, x0, y0 := int(p[0]), int(p[1]), int(p[2]), int(p[3])
				if y%dy == y0 && w > x0 {
					raw += 1 + ((w-x0+dx-1)/dx*bits+7)/8
				}
			}
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write(make([]byte, raw))
	_ = zw.Close()
	return pngChunk(pngChunk(pngHead(w, h, k), "IDAT", z.Bytes()), "IEND", nil)
}

type jpegKind struct {
	progressive bool
	/* sampling of each component, 0x22 for 2x2 */
	sampling []byte
	ids      string
	/* an Adobe segment with transform 0: RGB or CMYK */
	adobe bool
}

/* jpegHead is a JPEG up to its pixels, with the scan header. */
func jpegHead(w, h int, k jpegKind) []byte {
	segment := func(out []byte, marker byte, body []byte) []byte {
		out = binary.BigEndian.AppendUint16(append(out, 0xFF, marker), uint16(len(body)+2))
		return append(out, body...)
	}
	n := byte(len(k.sampling))
	ids := k.ids
	if ids == "" {
		ids = "\x01\x02\x03\x04"
	}
	out := []byte{0xFF, 0xD8}
	if k.adobe {
		out = segment(out, 0xEE, append([]byte("Adobe"), 0, 100, 0, 0, 0, 0, 0))
	}
	frame, scan := []byte{8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), n}, []byte{n}
	for i, s := range k.sampling {
		frame, scan = append(frame, ids[i], s, 0), append(scan, ids[i], 0)
	}
	if k.progressive {
		out, scan = segment(out, 0xC2, frame), append(scan, 0, 0, 0)
	} else {
		out, scan = segment(out, 0xC0, frame), append(scan, 0, 63, 0)
	}
	/* one 1-bit code, for the value 0, in both tables */
	for _, table := range []byte{0x00, 0x10} {
		out = segment(out, 0xC4, append(append([]byte{table, 1}, make([]byte, 15)...), 0))
	}
	return segment(out, 0xDA, scan)
}

/* plainJPEG: every coefficient is 0, which is a 0 bit or two for each block. */
func plainJPEG(w, h int, k jpegKind) []byte {
	return append(append(jpegHead(w, h, k), make([]byte, w*h/16)...), 0xFF, 0xD9)
}

/* bitWriter writes the lowest bit first, as lossless WebP does. */
type bitWriter struct {
	out []byte
	n   int
}

func (b *bitWriter) put(v uint32, n int) {
	for i := range n {
		if b.n%8 == 0 {
			b.out = append(b.out, 0)
		}
		b.out[b.n/8] |= byte(v>>i&1) << (b.n % 8)
		b.n++
	}
}

/* group is five codes with the one symbol 0, so a pixel takes no bits. */
func (b *bitWriter) group() {
	for range 5 {
		b.put(1, 4)
	}
}

/* tileMap is an image inside the image: no color cache, one group. */
func (b *bitWriter) tileMap() {
	b.put(0, 1)
	b.group()
}

/* losslessStream uses the predictor, color and 16-color palette transforms and a map of groups. */
func losslessStream() []byte {
	b := &bitWriter{}
	for transform := range uint32(2) {
		b.put(1, 1)
		b.put(transform, 2)
		b.put(0, 3)
		b.tileMap()
	}
	b.put(1, 1)
	b.put(3, 2)
	b.put(15, 8)
	b.tileMap()
	b.put(0, 1)
	b.put(0, 1)
	b.put(1, 1)
	b.put(0, 3)
	b.tileMap()
	b.group()
	return b.out
}

func webpFile(chunks ...[]byte) []byte {
	body := append([]byte("WEBP"), bytes.Join(chunks, nil)...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

func webpChunk(name string, body []byte) []byte {
	out := append(binary.LittleEndian.AppendUint32([]byte(name), uint32(len(body))), body...)
	return append(out, make([]byte, len(body)%2)...)
}

func losslessChunk(w, h int) []byte {
	b := &bitWriter{}
	b.put(0x2F, 8)
	b.put(uint32(w-1), 14)
	b.put(uint32(h-1), 14)
	b.put(0, 4)
	return webpChunk("VP8L", append(b.out, losslessStream()...))
}

/* lossyChunk is a key frame whose every choice is 0. */
func lossyChunk(w, h int) []byte {
	const first = 100_000
	out := []byte{first & 7 << 5, first >> 3 & 0xFF, first >> 11, 0x9D, 0x01, 0x2A, byte(w), byte(w >> 8), byte(h), byte(h >> 8)}
	return webpChunk("VP8 ", append(out, make([]byte, 2*first)...))
}

func alphaChunks(w, h int, packed bool) []byte {
	head := []byte{0x10, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), 0, byte(h - 1), byte((h - 1) >> 8), 0}
	alpha := append([]byte{0}, make([]byte, w*h)...)
	if packed {
		alpha = append([]byte{1}, losslessStream()...)
	}
	return append(webpChunk("VP8X", head), webpChunk("ALPH", alpha)...)
}

/* decodeAllocates decodes for real and returns the bytes it allocated. */
func decodeAllocates(t *testing.T, data []byte) int64 {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	m, _, err := image.Decode(bytes.NewReader(data))
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("does not decode: %v", err)
	}
	runtime.KeepAlive(m)
	return int64(after.TotalAlloc - before.TotalAlloc)
}

func TestDecodeCostCoversRealDecode(t *testing.T) {
	const w, h = 1001, 701
	rgb, half, ycck := []byte{0x11, 0x11, 0x11}, []byte{0x22, 0x11, 0x11}, []byte{0x22, 0x11, 0x11, 0x22}
	cases := []struct {
		name string
		data []byte
		/* the header says exactly what is needed, so the cost may not be far above it either */
		exact bool
	}{
		{"png gray 1", plainPNG(w, h, pngKind{depth: 1}), true},
		{"png gray 8", plainPNG(w, h, pngKind{depth: 8}), true},
		{"png gray 8 transparent", plainPNG(w, h, pngKind{depth: 8, transparent: true}), true},
		{"png palette 8", plainPNG(w, h, pngKind{depth: 8, colorType: 3, transparent: true}), true},
		{"png rgb 8", plainPNG(w, h, pngKind{depth: 8, colorType: 2}), true},
		{"png rgba 8", plainPNG(w, h, pngKind{depth: 8, colorType: 6}), true},
		{"png gray 16", plainPNG(w, h, pngKind{depth: 16}), true},
		{"png gray 16 transparent", plainPNG(w, h, pngKind{depth: 16, transparent: true}), true},
		{"png gray alpha 16", plainPNG(w, h, pngKind{depth: 16, colorType: 4}), true},
		{"png rgb 16", plainPNG(w, h, pngKind{depth: 16, colorType: 2}), true},
		{"png rgba 16", plainPNG(w, h, pngKind{depth: 16, colorType: 6}), true},
		{"png with notes", withNotes(plainPNG(w, h, pngKind{depth: 8, colorType: 2}), 500), false},
		{"png one row", plainPNG(w*h, 1, pngKind{depth: 16, colorType: 6}), true},
		{"png interlaced palette 4", plainPNG(w, h, pngKind{depth: 4, colorType: 3, interlace: 1}), true},
		{"png interlaced rgb 8", plainPNG(w, h, pngKind{depth: 8, colorType: 2, interlace: 1}), true},
		{"png interlaced rgba 16", plainPNG(w, h, pngKind{depth: 16, colorType: 6, interlace: 1}), true},
		{"jpeg gray", plainJPEG(w, h, jpegKind{sampling: []byte{0x22}}), true},
		{"jpeg 4:2:0", plainJPEG(w, h, jpegKind{sampling: half}), true},
		{"jpeg 4:4:4", plainJPEG(w, h, jpegKind{sampling: rgb}), true},
		{"jpeg rgb by adobe", plainJPEG(w, h, jpegKind{sampling: rgb, adobe: true}), true},
		{"jpeg rgb by name", plainJPEG(w, h, jpegKind{sampling: rgb, ids: "RGB"}), true},
		{"jpeg cmyk", plainJPEG(w, h, jpegKind{sampling: []byte{0x11, 0x11, 0x11, 0x11}, adobe: true}), true},
		{"jpeg cmyk 4:2:0", plainJPEG(w, h, jpegKind{sampling: ycck, adobe: true}), true},
		{"progressive gray", plainJPEG(w, h, jpegKind{progressive: true, sampling: []byte{0x11}}), true},
		{"progressive 4:2:0", plainJPEG(w, h, jpegKind{progressive: true, sampling: half}), true},
		{"progressive 4:2:2", plainJPEG(w, h, jpegKind{progressive: true, sampling: []byte{0x21, 0x11, 0x11}}), true},
		{"progressive 4:4:4", plainJPEG(w, h, jpegKind{progressive: true, sampling: rgb}), true},
		{"progressive cmyk", plainJPEG(w, h, jpegKind{progressive: true, sampling: ycck, adobe: true}), true},
		{"webp lossy", webpFile(lossyChunk(w, h)), false},
		{"webp lossless", webpFile(losslessChunk(w, h)), false},
		{"webp lossy, plain alpha", webpFile(alphaChunks(w, h, false), lossyChunk(w, h)), false},
		{"webp lossy, packed alpha", webpFile(alphaChunks(w, h, true), lossyChunk(w, h)), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ct, cfg, err := inspect(c.data)
			if err != nil {
				t.Fatal(err)
			}
			cost, _ := decodeCost(ct, c.data, cfg.Width, cfg.Height)
			used := decodeAllocates(t, c.data)
			t.Logf("cost %d, used %d", cost, used)
			if bytes.Contains(c.data, []byte("VP8L")) || c.name == "webp lossy, packed alpha" {
				/* these files have one group: without the room for the others the bitmaps still fit */
				cost -= (webpMaxGroups - 1) * webpGroupBytes
			}
			if used > cost {
				t.Errorf("decoding took %d bytes, more than the cost %d", used, cost)
			}
			if c.exact && cost-used > decodeBase {
				t.Errorf("cost %d is far above the %d bytes decoding took", cost, used)
			}
		})
	}
}

/* Only headers here: what passes inspect is never decoded in this test. */
func TestInspectLimitsDecodeCost(t *testing.T) {
	half, full := []byte{0x22, 0x11, 0x11}, []byte{0x11, 0x11, 0x11}
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"40MP 16-bit png", pngHead(8000, 5000, pngKind{depth: 16, colorType: 6}), "PLAN054"},
		{"40MP progressive 4:4:4", jpegHead(8000, 5000, jpegKind{progressive: true, sampling: full}), "PLAN054"},
		{"40MP 8-bit png", pngHead(8000, 5000, pngKind{depth: 8, colorType: 6}), ""},
		{"40MP jpeg 4:2:0", jpegHead(8000, 5000, jpegKind{sampling: half}), ""},
		{"40MP jpeg 4:4:4", jpegHead(8000, 5000, jpegKind{sampling: full}), ""},
		{"12MP jpeg 4:2:0", jpegHead(4000, 3000, jpegKind{sampling: half}), ""},
		{"12MP progressive 4:2:0", jpegHead(4000, 3000, jpegKind{progressive: true, sampling: half}), ""},
		{"12MP lossy webp", webpFile(lossyChunk(4000, 3000)), ""},
		{"12MP lossless webp", webpFile(losslessChunk(4000, 3000)), ""},
		{"over 40MP stays PLAN050", pngHead(8000, 5001, pngKind{depth: 16, colorType: 6}), "PLAN050"},
	}
	for _, c := range cases {
		_, _, err := inspect(c.data)
		if c.code == "" && err != nil || c.code != "" && code(err) != c.code {
			t.Errorf("%s: %v, want %q", c.name, err, c.code)
		}
	}
	/* Check refuses these before decoding: they have no pixels, which would be PLAN049. */
	for _, c := range cases[:2] {
		if _, err := Check(c.data); code(err) != "PLAN054" {
			t.Errorf("Check %s: %v", c.name, err)
		}
	}
}

func TestDecodeCostOfUnknownHeader(t *testing.T) {
	for _, ct := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
		for _, data := range [][]byte{nil, make([]byte, 64), {0xFF, 0xD8, 0xFF, 0xFF, 0xFF}} {
			if c, ok := decodeCost(ct, data, 1, 1); ok {
				t.Errorf("%s % x: cost %d", ct, data, c)
			}
		}
	}
}

/* withNotes adds n small text chunks before the end of a PNG. */
func withNotes(png []byte, n int) []byte {
	out := bytes.Clone(png[:len(png)-12])
	for range n {
		out = pngChunk(out, "tEXt", []byte("Comment\x00made up"))
	}
	return pngChunk(out, "IEND", nil)
}

/* 읽을 수 없는 사진은 거절한다: inspect alone refuses these, before any pixel is read. */
func TestInspectRefusesUnreadable(t *testing.T) {
	const w, h = 64, 48
	plain, packed := alphaChunks(w, h, false), alphaChunks(w, h, true)
	alphaOnly := plain[18:]
	long := lossyChunk(w, h)
	binary.LittleEndian.PutUint32(long[4:], uint32(len(long)-8+1))
	longFile := webpFile(long)
	binary.LittleEndian.PutUint32(longFile[4:], uint32(len(longFile)))
	still := plainPNG(w, h, pngKind{depth: 8, colorType: 2})
	/* IHDR, IDAT and IEND are three more */
	most := withNotes(still, pngMaxChunks-3)
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"webp 1", webpFile(packed, alphaOnly, lossyChunk(w, h)), "PLAN049"},
		{"webp 2", webpFile(plain, losslessChunk(w, h)), "PLAN049"},
		{"webp 3", longFile, "PLAN049"},
		{"webp 4", webpFile(plain, long), "PLAN049"},
		{"webp animation", webpFile(plain[:18], webpChunk("ANIM", make([]byte, 6)),
			webpChunk("ANMF", append(make([]byte, 16), lossyChunk(w, h)...))), "PLAN049"},
		{"png 1", withNotes(still, pngMaxChunks-2), "PLAN049"},
		{"png most chunks", most, ""},
		{"webp alpha", webpFile(plain, lossyChunk(w, h)), ""},
		{"webp lossless", webpFile(plain[:18], losslessChunk(w, h)), ""},
	}
	for _, c := range cases {
		if _, _, err := image.DecodeConfig(bytes.NewReader(c.data)); err != nil {
			t.Errorf("%s: the header alone is already refused: %v", c.name, err)
		}
		_, _, err := inspect(c.data)
		if c.code == "" && err != nil || c.code != "" && code(err) != c.code {
			t.Errorf("%s: %v, want %q", c.name, err, c.code)
		}
	}
	if _, err := Check(most); err != nil {
		t.Errorf("png most chunks: %v", err)
	}
}

/* What phones and editors add around the pixels does not get a picture refused. */
func TestCheckTakesFilesWithMetadata(t *testing.T) {
	const w, h = 640, 480
	jpegSegment := func(marker byte, head string, size int) []byte {
		out := binary.BigEndian.AppendUint16([]byte{0xFF, marker}, uint16(2+len(head)+size))
		return append(append(out, head...), make([]byte, size)...)
	}
	photo := plainJPEG(w, h, jpegKind{sampling: []byte{0x22, 0x11, 0x11}})
	phone := append(bytes.Clone(photo[:2]), jpegSegment(0xE1, "Exif\x00\x00II*\x00\x08\x00\x00\x00", 40_000)...)
	phone = append(phone, jpegSegment(0xE1, "http://ns.adobe.com/xap/1.0/\x00", 60_000)...)
	for range 4 {
		phone = append(phone, jpegSegment(0xE2, "ICC_PROFILE\x00\x01\x04", 60_000)...)
	}
	phone = append(phone, photo[2:]...)

	still := plainPNG(w, h, pngKind{depth: 8, colorType: 6})
	const ihdrEnd = 8 + 25
	edited := pngChunk(bytes.Clone(still[:ihdrEnd]), "iCCP", make([]byte, 3000))
	edited = pngChunk(edited, "iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), make([]byte, 60_000)...))
	edited = withNotes(append(edited, still[ihdrEnd:]...), 300)

	/* close to MaxBytes, its pixels in pieces of 8 KB */
	const side = 1600
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.NoCompression)
	_, _ = zw.Write(make([]byte, side*(1+4*side)))
	_ = zw.Close()
	pieces := pngHead(side, side, pngKind{depth: 8, colorType: 6})
	for b := z.Bytes(); len(b) > 0; {
		n := min(len(b), 8192)
		pieces, b = pngChunk(pieces, "IDAT", b[:n]), b[n:]
	}
	pieces = pngChunk(pieces, "IEND", nil)

	alpha := alphaChunks(w, h, false)
	odd := lossyChunk(w, h)
	odd = append(odd, 0)
	binary.LittleEndian.PutUint32(odd[4:], uint32(len(odd)-8))
	cases := []struct {
		name string
		data []byte
	}{
		{"jpeg with exif, xmp and color profile", phone},
		{"png with text, xmp and color profile", edited},
		{"png in 8 KB pieces", pieces},
		{"webp with color profile, exif and xmp", webpFile(alpha[:18], webpChunk("ICCP", make([]byte, 3001)), alpha[18:],
			lossyChunk(w, h), webpChunk("EXIF", make([]byte, 40_001)), webpChunk("XMP ", make([]byte, 6000)))},
		{"webp without the last padding byte", webpFile(odd)},
	}
	for _, c := range cases {
		if _, err := Check(c.data); err != nil {
			t.Errorf("%s (%d bytes): %v", c.name, len(c.data), err)
		}
	}
}

/* fullCode gives each of n symbols a code of L or L+1 bits; symbol 0 is L zero bits. */
func (b *bitWriter) fullCode(n int) {
	short := bits.Len(uint(n)) - 1
	b.put(0, 1)
	b.put(15, 4)
	for _, l := range []int{17, 18, 0, 1, 2, 3, 4, 5, 16, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15} {
		if l == short || l == short+1 {
			b.put(1, 3)
		} else {
			b.put(0, 3)
		}
	}
	b.put(0, 1)
	for s := range n {
		if s < 2<<short-n {
			b.put(0, 1)
		} else {
			b.put(1, 1)
		}
	}
}

/* fullGroup is five codes that use every symbol; cache is the number of color cache entries. */
func (b *bitWriter) fullGroup(cache int) {
	for _, n := range []int{256 + 24 + cache, 256, 256, 256, 40} {
		b.fullCode(n)
	}
}

/* A small lossless WebP with a full group for each tile. */
func TestDecodeCostCoversFullGroups(t *testing.T) {
	const side, groups = 40, 100
	b := &bitWriter{}
	b.put(0x2F, 8)
	b.put(side-1, 14)
	b.put(side-1, 14)
	b.put(0, 4)
	/* no transform, a color cache of 2048, a map with a group for each 4x4 tile */
	b.put(0, 1)
	b.put(1, 1)
	b.put(11, 4)
	b.put(1, 1)
	b.put(0, 3)
	b.put(0, 1)
	b.fullGroup(0)
	for i := range uint32(groups) {
		/* the group number in green, highest bit first; red, blue and alpha 0 */
		b.put(uint32(bits.Reverse8(uint8(i))), 8)
		b.put(0, 24)
	}
	for range groups {
		b.fullGroup(1 << 11)
	}
	for range side * side {
		b.put(0, 11+24)
	}
	data := webpFile(webpChunk("VP8L", b.out))
	ct, cfg, err := inspect(data)
	if err != nil {
		t.Fatal(err)
	}
	cost, _ := decodeCost(ct, data, cfg.Width, cfg.Height)
	used := decodeAllocates(t, data)
	/* the lists for building a group, dropped before the next one */
	const lists = 24 << 10
	t.Logf("cost %d, used %d", cost, used)
	if used > cost+groups*lists {
		t.Errorf("decoding took %d bytes, more than the cost %d and %d for the lists", used, cost, groups*lists)
	}
	if used < groups*webpGroupBytes*9/10 {
		t.Errorf("decoding took only %d bytes: the groups are not full", used)
	}
}

/* The frame is found behind the bytes image/jpeg skips over: stray, fill and restart markers. */
func TestJPEGFrameBehindSkippedBytes(t *testing.T) {
	plain := jpegHead(64, 64, jpegKind{progressive: true, sampling: []byte{0x11, 0x11, 0x11}})
	data := append([]byte{0xFF, 0xD8, 0x00, 0x07, 0xFF, 0x00, 0xFF, 0xD0, 0xFF, 0xFF}, plain[2:]...)
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 64 {
		t.Fatalf("image/jpeg does not read it: %v", err)
	}
	got, ok := decodeCost("image/jpeg", data, 64, 64)
	if want, _ := decodeCost("image/jpeg", plain, 64, 64); !ok || got != want {
		t.Fatalf("cost %d, want %d", got, want)
	}
}

/* Reading pixels may not allocate for each one: that would come on top of the decode cost. */
func TestShrinkDoesNotAllocatePerPixel(t *testing.T) {
	r := image.Rect(0, 0, 64, 64)
	for _, m := range []image.Image{
		image.NewRGBA(r), image.NewRGBA64(r), image.NewNRGBA64(r), image.NewGray16(r), image.NewCMYK(r),
		image.NewNYCbCrA(r, image.YCbCrSubsampleRatio420),
	} {
		if n := testing.AllocsPerRun(5, func() { shrink(m, ThumbnailSide) }); n > 10 {
			t.Errorf("%T: %v allocations", m, n)
		}
	}
}
