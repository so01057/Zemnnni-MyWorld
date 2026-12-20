package reviews

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"unicode"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/thumb"
)

// Upload limits.
const (
	MaxPhotoBytes = 20 << 20
	MaxPhotos     = 200
	maxStem       = 40
)

// Content types a photo may have, with the extension of its export name.
var extensions = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/heic": "heic",
}

/*
DetectType tells the photo format from the file's first bytes, never from the name or the
header the client sent. HEIC is an ISO-BMFF file whose ftyp box names a HEIF brand.
*/
func DetectType(b []byte) (string, bool) {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg", true
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "image/png", true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp", true
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		switch string(b[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "hevm", "hevs", "mif1", "msf1":
			return "image/heic", true
		}
	}
	return "", false
}

/*
FileName is a photo's export name: the order as two digits, the original name's stem made safe
for any file system, and the extension of its real type. 01_front.jpg, 02_IMG_0001.heic.
*/
func FileName(order int, original, contentType string) string {
	stem := strings.TrimSuffix(path.Base(strings.ReplaceAll(original, "\\", "/")), path.Ext(original))
	var b strings.Builder
	n := 0
	for _, r := range stem {
		if n >= maxStem {
			break
		}
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case unicode.IsSpace(r) || r == '.':
			b.WriteRune('_')
		default:
			continue
		}
		n++
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		s = "photo"
	}
	ext := extensions[contentType]
	if ext == "" {
		ext = "bin"
	}
	return fmt.Sprintf("%02d_%s.%s", order, s, ext)
}

// Part is one file of an upload: its name as the client sent it and its bytes.
type Part struct {
	Name string
	Body io.Reader
}

// Parts gives the files of an upload one at a time, so a request never holds every photo in
// memory. Next returns io.EOF after the last one.
type Parts interface {
	Next() (*Part, error)
}

/*
AddPhotos stores each uploaded file in the bucket as it arrives, then adds the rows in one
transaction at the end of the review's order. Each file must be one of the four formats by its
bytes and at most MaxPhotoBytes; the review holds at most MaxPhotos. On any failure the files
stored by this request are removed again and nothing is added.
*/
func (s *Service) AddPhotos(ctx context.Context, a Actor, id string, parts Parts) ([]Photo, error) {
	r, err := s.editable(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if r.DraftingYn == "Y" {
		return nil, ErrDrafting
	}
	var staged []Photo
	fail := func(err error) ([]Photo, error) {
		for _, p := range staged {
			if derr := s.files.Delete(context.WithoutCancel(ctx), p.ObjectKey); derr != nil {
				slog.WarnContext(ctx, "[Service] 올리다 만 사진 파일을 지우지 못함", "reviewId", id, "err", derr)
			}
		}
		return nil, err
	}
	for {
		part, err := parts.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(response.ErrInvalidRequest)
		}
		if r.PhotoCount+len(staged)+1 > MaxPhotos {
			return fail(ErrPhotoCount)
		}
		data, err := io.ReadAll(io.LimitReader(part.Body, MaxPhotoBytes+1))
		if err != nil {
			return fail(response.ErrInvalidRequest)
		}
		if len(data) > MaxPhotoBytes {
			return fail(ErrPhotoSize)
		}
		ct, ok := DetectType(data)
		if !ok {
			return fail(ErrPhotoType)
		}
		sum := sha256Hex(data)
		p := Photo{PhotoID: ids.NewULID(), OriginalName: originalName(part.Name), ContentType: ct, Size: int64(len(data)), SHA256: &sum}
		p.ObjectKey = "reviews/" + id + "/" + p.PhotoID
		if err := s.files.Put(ctx, p.ObjectKey, ct, data); err != nil {
			return fail(err)
		}
		staged = append(staged, p)
	}
	if len(staged) == 0 {
		return nil, &response.Error{Status: 400, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.",
			Fields: map[string]string{"files": "사진 파일을 한 장 이상 넣어 주세요."}}
	}
	if err := s.store.AddPhotos(ctx, id, staged, MaxPhotos, a.ID); err != nil {
		return fail(err)
	}
	slog.InfoContext(ctx, "[Service] 사진 올림", "reviewId", id, "count", len(staged))
	return s.photos(ctx, id)
}

/* originalName keeps the base name the client sent, bounded, without folders. */
func originalName(n string) string {
	n = strings.TrimSpace(path.Base(strings.ReplaceAll(n, "\\", "/")))
	if n == "" || n == "." || n == "/" {
		n = "photo"
	}
	return truncate(n, 255)
}

/*
SizeKey is where a photo's smaller JPEG of the given size (a name in thumb.Sizes) is kept: next
to the original, under the same review prefix, so removing the review's prefix removes it too.
The thumb size keeps the .thumb.jpg key it always had.
*/
func SizeKey(objectKey, size string) string { return objectKey + "." + size + ".jpg" }

/*
PhotoSized is one photo in a smaller size for the view endpoint, under the same rules as the
original. It is made the first time it is asked for and kept under SizeKey, so photos uploaded
before a size existed get it on their first view with nothing to backfill. One decode makes every
size; the others are kept too when they are missing, so a HEIC is converted once per photo. Two
first requests at once make the same bytes, so both may write. A photo that gives no image
answers REVIEW022; the log names only the review and the photo, never the file.
*/
func (s *Service) PhotoSized(ctx context.Context, a Actor, id, photoID, size string) (Photo, []byte, error) {
	if _, err := s.own(ctx, a, id); err != nil {
		return Photo{}, nil, err
	}
	p, err := s.photo(ctx, id, photoID)
	if err != nil {
		return Photo{}, nil, err
	}
	data, err := s.sized(ctx, id, p, size)
	if err != nil {
		return Photo{}, nil, err
	}
	return p, data, nil
}

/* sized is PhotoSized after the access check: the kept JPEG, or a new one made and kept. */
func (s *Service) sized(ctx context.Context, id string, p Photo, size string) ([]byte, error) {
	photoID := p.PhotoID
	data, err := s.files.Get(ctx, SizeKey(p.ObjectKey, size))
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, objectstore.ErrNotFound) {
		return nil, err
	}
	orig, err := s.files.Get(ctx, p.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, ErrPhotoNotFound
	}
	if err != nil {
		return nil, err
	}
	all, err := s.thumbs.Make(ctx, p.ContentType, orig)
	if errors.Is(err, thumb.ErrCannotMake) {
		slog.WarnContext(ctx, "[Service] 작은 사진을 만들지 못함", "reviewId", id, "photoId", photoID, "size", size, "err", err)
		return nil, ErrThumbnail
	}
	if err != nil {
		return nil, err
	}
	var kept []string
	for name, b := range all {
		key := SizeKey(p.ObjectKey, name)
		if name != size {
			/* An existing size stays as it is: the browser keeps it for a year. */
			if _, err := s.files.Get(ctx, key); !errors.Is(err, objectstore.ErrNotFound) {
				continue
			}
		}
		if err := s.files.Put(ctx, key, "image/jpeg", b); err != nil {
			slog.WarnContext(ctx, "[Service] 작은 사진을 저장하지 못함, 다음에 다시 만듦", "reviewId", id, "photoId", photoID, "size", name, "err", err)
			continue
		}
		kept = append(kept, key)
	}
	/* The photo may have been deleted while these were made; then they go too. */
	if _, err := s.photo(ctx, id, photoID); errors.Is(err, ErrPhotoNotFound) {
		for _, key := range kept {
			if derr := s.files.Delete(context.WithoutCancel(ctx), key); derr != nil {
				slog.WarnContext(ctx, "[Service] 지운 사진의 작은 사진을 지우지 못함", "reviewId", id, "photoId", photoID, "err", derr)
			}
		}
	}
	return all[size], nil
}
