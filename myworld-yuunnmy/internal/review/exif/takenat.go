// Package exif reads from a photo file when it was taken, and nothing else: the location a phone
// writes beside it is never looked at. Pure functions over the file's bytes, every length checked.
package exif

import (
	"encoding/binary"
	"strings"
	"time"
)

/* The tags read: the pointer from IFD0 to the Exif IFD, and the two times in it. The GPS IFD (0x8825) is never followed. */
const (
	tagExifIFD  = 0x8769
	tagOriginal = 0x9003
	tagCreate   = 0x9004
)

/* Bounds of what is walked, so a made-up file cannot keep the reader busy. */
const (
	maxEntries = 1000
	maxItems   = 10000
	/* maxExtents is over all the items of a file together. */
	maxExtents = 10000
)

/* firstYear is the earliest year a digital photo is believed. */
const firstYear = 1990

// layout is how EXIF writes a time: the camera's own clock, with no zone.
const layout = "2006:01:02 15:04:05"

/*
TakenAt is when the camera says the photo was taken, DateTimeOriginal or else CreateDate, as the
camera's own clock showed it (kept in UTC only for want of a zone; it is no instant). contentType is
the photo's real type: a JPEG or a HEIC is read, any other has none. nil when the file does not say,
is broken, or says a time that cannot be: 0000:00:00, before firstYear, or more than a day past now
(a day, because the camera's zone is not known).
*/
func TakenAt(contentType string, data []byte, now time.Time) *time.Time {
	var tiff []byte
	switch contentType {
	case "image/jpeg":
		tiff = jpegExif(data)
	case "image/heic":
		tiff = heicExif(data)
	}
	for _, s := range times(tiff) {
		t, err := time.Parse(layout, s)
		if err == nil && t.Year() >= firstYear && t.Before(now.Add(24*time.Hour)) {
			return &t
		}
	}
	return nil
}

/* jpegExif is the TIFF block of a JPEG's Exif segment, nil without one. Only the segments before the image data are read. */
func jpegExif(b []byte) []byte {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return nil
	}
	for i := 2; i+4 <= len(b); {
		if b[i] != 0xFF {
			return nil
		}
		marker := b[i+1]
		if marker == 0xFF {
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 {
			return nil
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			return nil
		}
		seg := b[i+4 : i+2+n]
		if marker == 0xE1 && strings.HasPrefix(string(seg[:min(6, len(seg))]), "Exif\x00\x00") {
			return seg[6:]
		}
		i += 2 + n
	}
	return nil
}

/* times are the texts of DateTimeOriginal and CreateDate in a TIFF block, in that order, those that are there. */
func times(t []byte) []string {
	if len(t) < 8 {
		return nil
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return nil
	}
	if bo.Uint16(t[2:]) != 42 {
		return nil
	}
	at := entry(t, bo, bo.Uint32(t[4:]), tagExifIFD)
	if at == nil || bo.Uint16(at[2:]) != 4 {
		return nil
	}
	ifd := bo.Uint32(at[8:])
	var out []string
	for _, tag := range []uint16{tagOriginal, tagCreate} {
		e := entry(t, bo, ifd, tag)
		/* ASCII, and long enough for a time: more than four bytes, so the value is an offset. */
		if e == nil || bo.Uint16(e[2:]) != 2 || bo.Uint32(e[4:]) < uint32(len(layout)) {
			continue
		}
		off := uint64(bo.Uint32(e[8:]))
		if off+uint64(len(layout)) <= uint64(len(t)) {
			out = append(out, string(t[off:off+uint64(len(layout))]))
		}
	}
	return out
}

/* entry is the 12 bytes of tag in the IFD at off, nil when it is not there. */
func entry(t []byte, bo binary.ByteOrder, off uint32, tag uint16) []byte {
	start := uint64(off)
	if start < 8 || start+2 > uint64(len(t)) {
		return nil
	}
	n := min(uint64(bo.Uint16(t[start:])), maxEntries)
	for k := range n {
		e := start + 2 + 12*k
		if e+12 > uint64(len(t)) {
			return nil
		}
		if bo.Uint16(t[e:]) == tag {
			return t[e : e+12]
		}
	}
	return nil
}
