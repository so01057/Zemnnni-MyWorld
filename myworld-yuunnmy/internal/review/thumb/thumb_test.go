package thumb

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

/*
TestMain turns the test binary into a fake heif-convert when YUUNNMY_FAKE_HEIF is set: ok writes
a made-up JPEG to the last argument, fail exits 1, sleep never finishes in time. Every mode
records its arguments to YUUNNMY_FAKE_HEIF_RECORD first.
*/
func TestMain(m *testing.M) {
	if mode := os.Getenv("YUUNNMY_FAKE_HEIF"); mode != "" {
		args := os.Args[1:]
		if p := os.Getenv("YUUNNMY_FAKE_HEIF_RECORD"); p != "" {
			_ = os.WriteFile(p, []byte(strings.Join(args, "\x00")), 0o600)
		}
		switch mode {
		case "ok":
			if err := os.WriteFile(args[len(args)-1], halves(900, 300, nil), 0o600); err != nil {
				os.Exit(3)
			}
			os.Exit(0)
		case "sleep":
			time.Sleep(30 * time.Second)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

/* halves is a made-up JPEG, red on the left half and blue on the right, with an optional APP1 segment. */
func halves(w, h int, app1 []byte) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{220, 30, 30, 255}
			if x >= w/2 {
				c = color.RGBA{30, 30, 220, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		panic(err)
	}
	if app1 == nil {
		return b.Bytes()
	}
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(app1)+2))
	return append(append(append([]byte{}, b.Bytes()[:2]...), append(seg, app1...)...), b.Bytes()[2:]...)
}

/* exif is an APP1 body whose IFD0 holds only the orientation tag. */
func exif(order binary.ByteOrder, o uint16) []byte {
	t := make([]byte, 8+2+12+4)
	if order == binary.LittleEndian {
		copy(t, "II")
	} else {
		copy(t, "MM")
	}
	order.PutUint16(t[2:], 42)
	order.PutUint32(t[4:], 8)
	order.PutUint16(t[8:], 1)
	order.PutUint16(t[10:], 0x0112)
	order.PutUint16(t[12:], 3)
	order.PutUint32(t[14:], 1)
	order.PutUint16(t[18:], o)
	return append([]byte("Exif\x00\x00"), t...)
}

func decoded(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, f, err := image.Decode(bytes.NewReader(b))
	if err != nil || f != "jpeg" {
		t.Fatalf("thumbnail is not a JPEG: %v %s", err, f)
	}
	return img
}

func redAt(img image.Image, x, y int) bool {
	r, _, b, _ := img.At(x, y).RGBA()
	return r > 2*b
}

func blueAt(img image.Image, x, y int) bool {
	r, _, b, _ := img.At(x, y).RGBA()
	return b > 2*r
}

func size(img image.Image) (int, int) { return img.Bounds().Dx(), img.Bounds().Dy() }

type noHEIF struct{ called bool }

func (n *noHEIF) ToJPEG(context.Context, []byte) ([]byte, error) {
	n.called = true
	return nil, errors.New("not here")
}

func TestJPEGShrinksToTheLongEdge(t *testing.T) {
	out, err := New(&noHEIF{}).Make(context.Background(), "image/jpeg", halves(1280, 960, nil))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, out[Thumb])
	if w, h := size(img); w != 640 || h != 480 {
		t.Fatalf("size = %dx%d", w, h)
	}
	if !redAt(img, 100, 240) || !blueAt(img, 540, 240) {
		t.Fatal("colors moved")
	}
}

func TestEverySizeComesFromOneMake(t *testing.T) {
	out, err := New(&noHEIF{}).Make(context.Background(), "image/jpeg", halves(4000, 3000, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(Sizes) {
		t.Fatalf("sizes = %d, want %d", len(out), len(Sizes))
	}
	for name, want := range map[string][2]int{Thumb: {640, 480}, Preview: {1280, 960}} {
		img := decoded(t, out[name])
		if w, h := size(img); w != want[0] || h != want[1] {
			t.Fatalf("%s = %dx%d", name, w, h)
		}
		if !redAt(img, want[0]/8, want[1]/2) || !blueAt(img, want[0]*7/8, want[1]/2) {
			t.Fatalf("%s: colors moved", name)
		}
	}
	/* A photo between the two sizes keeps its size for preview and is never enlarged. */
	small := made(New(&noHEIF{}).Make(context.Background(), "image/jpeg", halves(1000, 500, exif(binary.BigEndian, 6))))
	if w, h := size(decoded(t, small[Preview])); w != 500 || h != 1000 {
		t.Fatalf("preview of a 1000x500 = %dx%d, want 500x1000", w, h)
	}
	if w, h := size(decoded(t, small[Thumb])); w != 320 || h != 640 {
		t.Fatalf("thumb of a 1000x500 = %dx%d", w, h)
	}
}

/* countHEIF counts the conversions. */
type countHEIF struct {
	out   []byte
	calls int
}

func (c *countHEIF) ToJPEG(context.Context, []byte) ([]byte, error) {
	c.calls++
	return c.out, nil
}

func TestHEICIsConvertedOnceForEverySize(t *testing.T) {
	c := &countHEIF{out: halves(3000, 2000, nil)}
	out := made(New(c).Make(context.Background(), "image/heic", heicOf(3000, 2000)))
	if c.calls != 1 {
		t.Fatalf("conversions = %d, want 1", c.calls)
	}
	if w, h := size(decoded(t, out[Preview])); w != 1280 || h != 853 {
		t.Fatalf("heic preview = %dx%d", w, h)
	}
}

func TestEXIFOrientationIsApplied(t *testing.T) {
	/* 6: the stored pixels turn 90 degrees clockwise, so the left (red) half ends up on top. */
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		src := halves(1200, 600, exif(order, 6))
		if o := Orientation(src); o != 6 {
			t.Fatalf("orientation = %d", o)
		}
		out, err := New(&noHEIF{}).Make(context.Background(), "image/jpeg", src)
		if err != nil {
			t.Fatal(err)
		}
		img := decoded(t, out[Thumb])
		if w, h := size(img); w != 320 || h != 640 {
			t.Fatalf("size = %dx%d, want 320x640", w, h)
		}
		if !redAt(img, 160, 100) || !blueAt(img, 160, 540) {
			t.Fatal("orientation 6 must put the left half on top")
		}
	}
	/* 8 turns the other way: the right (blue) half on top. */
	img := decoded(t, must(New(&noHEIF{}).Make(context.Background(), "image/jpeg", halves(600, 300, exif(binary.BigEndian, 8)))))
	if w, h := size(img); w != 300 || h != 600 || !blueAt(img, 150, 100) || !redAt(img, 150, 500) {
		t.Fatalf("orientation 8 = %dx%d", w, h)
	}
}

func made(out Images, err error) Images {
	if err != nil {
		panic(err)
	}
	return out
}

/* must gives the thumb size, the one most tests look at. */
func must(out Images, err error) []byte {
	if err != nil {
		panic(err)
	}
	return out[Thumb]
}

func TestOrientationIgnoresBrokenEXIF(t *testing.T) {
	ok := exif(binary.BigEndian, 3)
	for name, b := range map[string][]byte{
		"none":         halves(8, 8, nil),
		"out of range": halves(8, 8, exif(binary.BigEndian, 9)),
		"cut":          halves(8, 8, ok[:14]),
		"bad order":    halves(8, 8, append([]byte("Exif\x00\x00XX"), ok[8:]...)),
		"not a jpeg":   []byte("plain text"),
		"empty":        nil,
	} {
		if o := Orientation(b); o != 1 {
			t.Errorf("%s: orientation = %d", name, o)
		}
	}
	if o := Orientation(halves(8, 8, ok)); o != 3 {
		t.Fatalf("orientation = %d", o)
	}
}

func TestEveryOrientationKeepsTheCorners(t *testing.T) {
	/* A 3x2 image with a marked top-left pixel: where it lands for each orientation. */
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	want := map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}}
	for o, p := range want {
		dst := Orient(src, o)
		if r, _, _, _ := dst.At(p.X, p.Y).RGBA(); r == 0 {
			t.Errorf("orientation %d: marked pixel not at %v", o, p)
		}
		if w, _ := size(dst); (o >= 5 && w != 2) || (o < 5 && w != 3) {
			t.Errorf("orientation %d: width %d", o, w)
		}
	}
}

func TestPNGIsNotEnlargedAndLosesAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	out := decoded(t, must(New(&noHEIF{}).Make(context.Background(), "image/png", b.Bytes())))
	if w, h := size(out); w != 300 || h != 200 {
		t.Fatalf("size = %dx%d", w, h)
	}
	if r, g, bl, _ := out.At(10, 10).RGBA(); r < 0xF000 || g < 0xF000 || bl < 0xF000 {
		t.Fatal("transparent pixels must turn white")
	}
}

func TestWebP(t *testing.T) {
	/* testdata/halves.webp: a made-up 800x400 lossless WebP, red left and blue right. */
	src, err := os.ReadFile("testdata/halves.webp")
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, must(New(&noHEIF{}).Make(context.Background(), "image/webp", src)))
	if w, h := size(img); w != 640 || h != 320 || !redAt(img, 100, 160) || !blueAt(img, 540, 160) {
		t.Fatalf("size = %dx%d", w, h)
	}
}

/* bombPNG is a 1x1 PNG whose header claims w x h pixels. */
func bombPNG(t *testing.T, w, h uint32) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	p := b.Bytes()
	ihdr := p[8+4 : 8+4+4+13]
	binary.BigEndian.PutUint32(ihdr[4:], w)
	binary.BigEndian.PutUint32(ihdr[8:], h)
	binary.BigEndian.PutUint32(p[8+4+4+13:], crc32.ChecksumIEEE(ihdr))
	return p
}

func TestTooManyPixelsIsRefusedBeforeDecoding(t *testing.T) {
	m := New(&noHEIF{})
	if _, err := m.Make(context.Background(), "image/png", bombPNG(t, 10000, 10000)); !errors.Is(err, ErrCannotMake) {
		t.Fatalf("a 100MP header must be refused: %v", err)
	}
	if _, err := m.Make(context.Background(), "image/png", []byte("\x89PNG\r\n\x1a\nbroken")); !errors.Is(err, ErrCannotMake) {
		t.Fatalf("a broken file: %v", err)
	}
	if _, err := m.Make(context.Background(), "image/gif", []byte("GIF89a")); !errors.Is(err, ErrCannotMake) {
		t.Fatalf("an unknown type: %v", err)
	}
	/* A HEIC that declares a huge image, none, or a broken one never reaches the tool. */
	for name, heic := range map[string][]byte{
		"400MP":     heicOf(20000, 20000),
		"no ispe":   []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00\x00\x00\x00\x08meta"),
		"cut ispe":  heicOf(640, 480)[:30],
		"zero size": heicOf(0, 480),
	} {
		h := &noHEIF{}
		if _, err := New(h).Make(context.Background(), "image/heic", heic); !errors.Is(err, ErrCannotMake) || h.called {
			t.Fatalf("%s: must be refused before the tool: %v called=%v", name, err, h.called)
		}
	}
}

/* heicOf is the start of a made-up HEIC: an ftyp box and one ispe property of w x h. */
func heicOf(w, h uint32) []byte {
	b := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00\x00\x00\x00\x14ispe\x00\x00\x00\x00")
	b = binary.BigEndian.AppendUint32(b, w)
	return binary.BigEndian.AppendUint32(b, h)
}

type fakeHEIF struct{ out []byte }

func (f fakeHEIF) ToJPEG(context.Context, []byte) ([]byte, error) { return f.out, nil }

func TestHEICGoesThroughTheTool(t *testing.T) {
	/* The tool already turned the pixels, so an orientation tag left in its JPEG is not applied again. */
	out := must(New(fakeHEIF{out: halves(1000, 500, exif(binary.BigEndian, 6))}).Make(context.Background(), "image/heic", heicOf(1000, 500)))
	if w, h := size(decoded(t, out)); w != 640 || h != 320 {
		t.Fatalf("size = %dx%d", w, h)
	}
	if _, err := New(&noHEIF{}).Make(context.Background(), "image/heic", heicOf(1000, 500)); !errors.Is(err, ErrCannotMake) {
		t.Fatalf("a failed conversion: %v", err)
	}
}

func TestACancelledRequestIsNotACannotMake(t *testing.T) {
	m := New(&noHEIF{})
	for range Slots {
		m.slot <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.Make(ctx, "image/jpeg", halves(8, 8, nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

/* fakeTool points a HeifConvert at the test binary in the given mode. */
func fakeTool(t *testing.T, mode string) (*HeifConvert, string, string) {
	dir := t.TempDir()
	record := filepath.Join(t.TempDir(), "args")
	c := NewHeifConvert(os.Args[0])
	c.Dir = dir
	c.Prlimit = ""
	c.env = []string{"YUUNNMY_FAKE_HEIF=" + mode, "YUUNNMY_FAKE_HEIF_RECORD=" + record}
	if v := os.Getenv("SYSTEMROOT"); v != "" {
		c.env = append(c.env, "SYSTEMROOT="+v)
	}
	return c, dir, record
}

func leftovers(t *testing.T, dir string) {
	t.Helper()
	if es, _ := os.ReadDir(dir); len(es) != 0 {
		t.Fatalf("temporary files left: %v", es)
	}
}

func TestHeifConvertRunsTheToolWithOnlyItsOwnPaths(t *testing.T) {
	c, dir, record := fakeTool(t, "ok")
	out, err := c.ToJPEG(context.Background(), []byte("made-up heic"))
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := size(decoded(t, out)); w != 900 {
		t.Fatalf("width = %d", w)
	}
	args, _ := os.ReadFile(record)
	a := strings.Split(string(args), "\x00")
	if len(a) != 4 || a[0] != "-q" || a[1] != "90" || filepath.Base(a[2]) != "in.heic" || filepath.Base(a[3]) != "out.jpg" ||
		!strings.HasPrefix(a[2], dir) {
		t.Fatalf("args = %q", a)
	}
	leftovers(t, dir)
}

/*
TestHeifConvertRunsUnderAMemoryLimit stands the test binary in for prlimit and checks the tool
is started through it with the address space limit, so a photo lying about its size kills only
the tool.
*/
func TestHeifConvertRunsUnderAMemoryLimit(t *testing.T) {
	c, dir, record := fakeTool(t, "ok")
	c.Prlimit, c.Path = os.Args[0], "heif-convert"
	if _, err := c.ToJPEG(context.Background(), []byte("made-up heic")); err != nil {
		t.Fatal(err)
	}
	args, _ := os.ReadFile(record)
	a := strings.Split(string(args), "\x00")
	if len(a) != 7 || a[0] != "--as=1073741824" || a[1] != "--" || a[2] != "heif-convert" || a[3] != "-q" ||
		filepath.Base(a[5]) != "in.heic" || filepath.Base(a[6]) != "out.jpg" {
		t.Fatalf("args = %q", a)
	}
	if def := NewHeifConvert(""); def.Prlimit != "prlimit" || def.Memory != HeifMemory {
		t.Fatalf("the default must run under prlimit: %+v", def)
	}
	leftovers(t, dir)
}

func TestHeifConvertFailureAndTimeoutCleanUp(t *testing.T) {
	c, dir, _ := fakeTool(t, "fail")
	if _, err := c.ToJPEG(context.Background(), []byte("x")); err == nil {
		t.Fatal("a failing tool must fail")
	}
	leftovers(t, dir)

	c, dir, _ = fakeTool(t, "sleep")
	c.Timeout = 300 * time.Millisecond
	start := time.Now()
	if _, err := c.ToJPEG(context.Background(), []byte("x")); !errors.Is(err, ErrHeifTimeout) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("the tool was not stopped at its timeout")
	}
	leftovers(t, dir)
	if _, err := New(c).Make(context.Background(), "image/heic", heicOf(640, 480)); !errors.Is(err, ErrCannotMake) {
		t.Fatalf("a timeout is a 422: %v", err)
	}
}

/*
TestRealHeifConvert runs libheif's own tools when they are installed (the service image has
them): heif-enc makes a HEIC from a made-up JPEG and heif-convert turns it back. Skipped otherwise.
*/
func TestRealHeifConvert(t *testing.T) {
	conv, err := exec.LookPath("heif-convert")
	if err != nil {
		t.Skip("heif-convert not installed")
	}
	enc, err := exec.LookPath("heif-enc")
	if err != nil {
		t.Skip("heif-enc not installed")
	}
	dir := t.TempDir()
	src, heic := filepath.Join(dir, "a.jpg"), filepath.Join(dir, "a.heic")
	if err := os.WriteFile(src, halves(1600, 800, nil), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(enc, "-o", heic, src).CombinedOutput(); err != nil {
		t.Skipf("heif-enc cannot encode here: %v %s", err, out)
	}
	data, err := os.ReadFile(heic)
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, must(New(NewHeifConvert(conv)).Make(context.Background(), "image/heic", data)))
	if w, h := size(img); w != 640 || h != 320 || !redAt(img, 100, 160) || !blueAt(img, 540, 160) {
		t.Fatalf("size = %dx%d", w, h)
	}
}
