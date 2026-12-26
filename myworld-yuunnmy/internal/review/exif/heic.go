package exif

import "encoding/binary"

/*
heicExif is the TIFF block of a HEIC's Exif item, nil without one. A HEIC is boxes in boxes
(ISO-BMFF): the meta box names its items in iinf and says in iloc where each one's bytes are.
*/
func heicExif(b []byte) []byte {
	meta := box(b, "meta")
	if len(meta) < 4 {
		return nil
	}
	meta = meta[4:]
	id, ok := exifItem(box(meta, "iinf"))
	if !ok {
		return nil
	}
	data := item(b, box(meta, "idat"), box(meta, "iloc"), id)
	if len(data) < 4 {
		return nil
	}
	/* The item starts with how far after these four bytes the TIFF block is (past "Exif\0\0"). */
	off := uint64(binary.BigEndian.Uint32(data)) + 4
	if off >= uint64(len(data)) {
		return nil
	}
	return data[off:]
}

/* box is the content of the first box of the given type among b's boxes, nil when there is none or a size is wrong. */
func box(b []byte, kind string) []byte {
	for len(b) >= 8 {
		size, head := uint64(binary.BigEndian.Uint32(b)), uint64(8)
		switch size {
		case 0:
			size = uint64(len(b))
		case 1:
			if len(b) < 16 {
				return nil
			}
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size < head || size > uint64(len(b)) {
			return nil
		}
		if string(b[4:8]) == kind {
			return b[head:size]
		}
		b = b[size:]
	}
	return nil
}

/* exifItem is the id of the item of type Exif in an iinf box. */
func exifItem(iinf []byte) (uint32, bool) {
	r := reader{b: iinf}
	version := r.uint(1)
	r.uint(3)
	n := r.uint(sizeIf(version == 0, 2, 4))
	for range min(n, maxItems) {
		size := r.uint(4)
		kind := r.take(4)
		if r.bad || size < 8 {
			return 0, false
		}
		e := reader{b: r.take(size - 8)}
		if r.bad {
			return 0, false
		}
		v := e.uint(1)
		e.uint(3)
		if string(kind) != "infe" || v < 2 {
			continue
		}
		id := e.uint(sizeIf(v == 2, 2, 4))
		e.uint(2)
		if string(e.take(4)) == "Exif" && !e.bad {
			return uint32(id), true
		}
	}
	return 0, false
}

/*
	item is the bytes of item id as the iloc box places them, in the file or in idat; nil when it is not whole

or the file lists more than maxExtents pieces.
*/
func item(file, idat, iloc []byte, id uint32) []byte {
	r := reader{b: iloc}
	version := r.uint(1)
	r.uint(3)
	sizes := r.uint(2)
	offSize, lenSize, baseSize, indexSize := sizes>>12, sizes>>8&15, sizes>>4&15, sizes&15
	if version == 0 {
		indexSize = 0
	}
	n := r.uint(sizeIf(version < 2, 2, 4))
	left := uint64(maxExtents)
	for range min(n, maxItems) {
		at := r.uint(sizeIf(version < 2, 2, 4))
		method := uint64(0)
		if version > 0 {
			method = r.uint(2) & 15
		}
		r.uint(2)
		base := r.uint(baseSize)
		extents := r.uint(2)
		if r.bad || extents > left {
			return nil
		}
		left -= extents
		src := file
		if method == 1 {
			src = idat
		}
		var out []byte
		for range extents {
			r.uint(indexSize)
			off, size := r.uint(offSize), r.uint(lenSize)
			if r.bad {
				return nil
			}
			if at != uint64(id) {
				continue
			}
			start := base + off
			if method > 1 || start < base || start > uint64(len(src)) || size > uint64(len(src))-start {
				return nil
			}
			if size == 0 {
				size = uint64(len(src)) - start
			}
			if len(out)+int(size) > len(file) {
				return nil
			}
			out = append(out, src[start:start+size]...)
		}
		if at == uint64(id) {
			return out
		}
	}
	return nil
}

func sizeIf(short bool, a, b uint64) uint64 {
	if short {
		return a
	}
	return b
}

/* reader takes big-endian numbers off b; past its end it turns bad and gives zeros. */
type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n uint64) []byte {
	if r.bad || n > uint64(len(r.b)) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) uint(size uint64) uint64 {
	if size > 8 {
		r.bad = true
		return 0
	}
	var v uint64
	for _, c := range r.take(size) {
		v = v<<8 | uint64(c)
	}
	return v
}
