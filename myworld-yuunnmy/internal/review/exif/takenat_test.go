package exif

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"testing"
	"time"
)

/* Every file here is made up byte by byte: no real photo, time or place. */

var uploaded = time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)

/* tiff is a TIFF block with an Exif IFD holding the given times (empty: no tag) and a GPS IFD with a made-up latitude. */
func tiff(bo binary.ByteOrder, original, create string) []byte {
	var b bytes.Buffer
	mark := "MM"
	if bo == binary.ByteOrder(binary.LittleEndian) {
		mark = "II"
	}
	b.WriteString(mark)
	w := func(vs ...any) {
		for _, v := range vs {
			_ = binary.Write(&b, bo, v)
		}
	}
	w(uint16(42), uint32(8))
	/* IFD0 at 8: two pointers, 30 bytes long; the GPS IFD at 38, 18 bytes; the Exif IFD at 56. */
	w(uint16(2), uint16(0x8769), uint16(4), uint32(1), uint32(56), uint16(0x8825), uint16(4), uint32(1), uint32(38), uint32(0))
	w(uint16(1), uint16(2), uint16(5), uint32(1), uint32(0), uint32(0))
	type tag struct {
		id   uint16
		text string
	}
	var tags []tag
	if original != "" {
		tags = append(tags, tag{0x9003, original})
	}
	if create != "" {
		tags = append(tags, tag{0x9004, create})
	}
	at := uint32(56 + 2 + 12*len(tags) + 4)
	w(uint16(len(tags)))
	for _, t := range tags {
		w(t.id, uint16(2), uint32(len(t.text)+1), at)
		at += uint32(len(t.text) + 1)
	}
	w(uint32(0))
	for _, t := range tags {
		b.WriteString(t.text + "\x00")
	}
	return b.Bytes()
}

func jpeg(t []byte) []byte {
	seg := append([]byte("Exif\x00\x00"), t...)
	b := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 4, 1, 1, 0xFF, 0xE1}
	b = binary.BigEndian.AppendUint16(b, uint16(len(seg)+2))
	b = append(b, seg...)
	return append(b, 0xFF, 0xDA, 0, 2, 0xFF, 0xD9)
}

func made(kind string, content ...[]byte) []byte {
	body := bytes.Join(content, nil)
	b := binary.BigEndian.AppendUint32(nil, uint32(len(body)+8))
	return append(append(b, kind...), body...)
}

/* heic is a HEIC with an image item and an Exif item of t, kept in mdat (method 0) or in idat (method 1). */
func heic(t []byte, inIdat bool) []byte { return heicOf(t, inIdat, 1) }

/* heicOf is heic with its image item in the given number of pieces. */
func heicOf(t []byte, inIdat bool, pieces int) []byte {
	exif := append([]byte{0, 0, 0, 6}, append([]byte("Exif\x00\x00"), t...)...)
	infe := func(id byte, kind string) []byte {
		return made("infe", []byte{2, 0, 0, 0, 0, id, 0, 0}, []byte(kind), []byte{0})
	}
	iinf := made("iinf", []byte{0, 0, 0, 0, 0, 2}, infe(1, "hvc1"), infe(2, "Exif"))
	ftyp := made("ftyp", []byte("heic\x00\x00\x00\x00mif1heic"))
	build := func(off uint32) []byte {
		method := byte(0)
		if inIdat {
			method = 1
		}
		loc := func(id, m byte, pieces int, off, n uint32) []byte {
			b := binary.BigEndian.AppendUint16([]byte{0, id, 0, m, 0, 0}, uint16(pieces))
			for range pieces {
				b = binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(b, off), n)
			}
			return b
		}
		iloc := made("iloc", []byte{1, 0, 0, 0, 0x44, 0, 0, 2}, loc(1, 0, pieces, 0, 4), loc(2, method, 1, off, uint32(len(exif))))
		parts := [][]byte{{0, 0, 0, 0}, made("hdlr", make([]byte, 12)), iinf, iloc}
		if inIdat {
			parts = append(parts, made("idat", exif))
		}
		return append(append([]byte{}, ftyp...), made("meta", parts...)...)
	}
	if inIdat {
		return build(0)
	}
	head := build(0)
	return append(build(uint32(len(head)+8)), made("mdat", exif)...)
}

func TestTakenAt(t *testing.T) {
	const day = "2026:05:17 10:05:30"
	want := time.Date(2026, 5, 17, 10, 5, 30, 0, time.UTC)
	le, be := binary.ByteOrder(binary.LittleEndian), binary.ByteOrder(binary.BigEndian)
	cut := func(b []byte, n int) []byte { return b[:len(b)-n] }
	for name, c := range map[string]struct {
		kind string
		data []byte
		ok   bool
	}{
		"jpeg, little endian":          {"image/jpeg", jpeg(tiff(le, day, "2020:01:01 00:00:00")), true},
		"jpeg, big endian":             {"image/jpeg", jpeg(tiff(be, day, "")), true},
		"jpeg, only the create date":   {"image/jpeg", jpeg(tiff(be, "", day)), true},
		"jpeg, a zero original":        {"image/jpeg", jpeg(tiff(be, "0000:00:00 00:00:00", day)), true},
		"heic in mdat":                 {"image/heic", heic(tiff(be, day, ""), false), true},
		"heic in idat":                 {"image/heic", heic(tiff(le, day, ""), true), true},
		"jpeg without exif":            {"image/jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 4, 1, 1, 0xFF, 0xDA, 0, 2}, false},
		"jpeg without times":           {"image/jpeg", jpeg(tiff(be, "", "")), false},
		"jpeg, zeros":                  {"image/jpeg", jpeg(tiff(be, "0000:00:00 00:00:00", "0000:00:00 00:00:00")), false},
		"jpeg, blanks":                 {"image/jpeg", jpeg(tiff(be, "    :  :     :  :  ", "")), false},
		"jpeg, no such day":            {"image/jpeg", jpeg(tiff(be, "2026:02:30 10:00:00", "")), false},
		"jpeg, before digital cameras": {"image/jpeg", jpeg(tiff(be, "1970:01:01 00:00:00", "")), false},
		"jpeg, two days after upload":  {"image/jpeg", jpeg(tiff(be, "2026:05:22 12:00:00", "")), false},
		"jpeg, cut inside the segment": {"image/jpeg", cut(jpeg(tiff(be, day, "")), 12), false},
		"jpeg, garbage in the segment": {"image/jpeg", jpeg(bytes.Repeat([]byte{0xAB}, 80)), false},
		"heic, zeros":                  {"image/heic", heic(tiff(be, "0000:00:00 00:00:00", ""), false), false},
		"heic without times":           {"image/heic", heic(tiff(be, "", ""), false), false},
		"heic, cut":                    {"image/heic", cut(heic(tiff(be, day, ""), false), 30), false},
		"heic without a meta box":      {"image/heic", made("ftyp", []byte("heic")), false},
		"a format that is not read":    {"image/png", jpeg(tiff(be, day, "")), false},
		"nothing":                      {"image/jpeg", nil, false},
	} {
		got := TakenAt(c.kind, c.data, uploaded)
		if (got != nil) != c.ok || (got != nil && !got.Equal(want)) {
			t.Errorf("%s: %v, want ok %v", name, got, c.ok)
		}
	}
}

/* A HEIC is read up to maxExtents pieces in all; past that only its time is left empty. */
func TestHEICItemsAreBounded(t *testing.T) {
	tf := tiff(binary.BigEndian, "2026:05:17 10:05:30", "")
	for pieces, ok := range map[int]bool{100: true, maxExtents - 1: true, maxExtents: false} {
		if got := TakenAt("image/heic", heicOf(tf, false, pieces), uploaded); (got != nil) != ok {
			t.Errorf("%d pieces: %v, want ok %v", pieces, got, ok)
		}
	}
}

/* A broken file never stops an upload: whatever bytes are turned or cut, the reader comes back. */
func TestABrokenFileNeverPanics(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	tf := tiff(binary.BigEndian, "2026:05:17 10:05:30", "2026:05:17 10:05:30")
	for _, src := range []struct {
		kind string
		data []byte
	}{{"image/jpeg", jpeg(tf)}, {"image/heic", heic(tf, false)}, {"image/heic", heic(tf, true)}} {
		for n := range src.data {
			TakenAt(src.kind, src.data[:n], uploaded)
		}
		for range 20000 {
			b := bytes.Clone(src.data)
			for range 1 + r.IntN(4) {
				b[r.IntN(len(b))] = byte(r.Uint32())
			}
			TakenAt(src.kind, b, uploaded)
		}
	}
}
