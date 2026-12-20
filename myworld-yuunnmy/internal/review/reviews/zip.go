package reviews

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/blocks"
)

// MissingFile is the zip entry that names the photos the bucket did not have.
const MissingFile = "missing.txt"

/* imageTypes are the block types that place photos, in the order the draft places them. */
var imageTypes = map[string]bool{blocks.TypeImage: true, "imageGroup": true, "imageStrip": true}

// ZipPhoto is one photo of the zip with the name it has there.
type ZipPhoto struct {
	Photo
	Name string
	/* Data, when set, is the entry's bytes and the bucket is not read: the sponsor code's file. */
	Data []byte
}

/*
PhotosZip is the photos of a review in the order the owner pastes them: the image blocks of the
draft (the version asked for, else the confirmed one), each photo once where it first appears,
then the photos the draft does not use in photo order. Without a draft it is the photo order.
Each is named by its place in that order, so 01_x.jpg is the first photo the draft shows. A
sponsored review with a sponsor code gets it first, as 00_협찬코드.html (the cleaned HTML in UTF-8,
its image never fetched); without one, a sponsor with a banner gets the banner first, as
00_협찬배너.<ext>.
*/
func (s *Service) PhotosZip(ctx context.Context, a Actor, id string, draftVersion int) ([]ZipPhoto, error) {
	r, err := s.own(ctx, a, id)
	if err != nil {
		return nil, err
	}
	sp, err := s.sponsor(ctx, r)
	if err != nil {
		return nil, err
	}
	var d *Draft
	if draftVersion > 0 {
		if d, err = s.store.Draft(ctx, id, draftVersion); err == nil && d == nil {
			err = ErrDraftNotFound
		}
	} else {
		d, err = s.store.ConfirmedDraft(ctx, id)
	}
	if err != nil {
		return nil, err
	}
	photos, err := s.photos(ctx, id)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]int, len(photos))
	for i, p := range photos {
		byName[p.FileName] = i
	}
	used := make([]bool, len(photos))
	var order []Photo
	if d != nil {
		for _, b := range d.Blocks {
			if i, ok := byName[strings.TrimSpace(b.File)]; ok && imageTypes[b.Type] && !used[i] {
				used[i] = true
				order = append(order, photos[i])
			}
		}
	}
	for i, p := range photos {
		if !used[i] {
			order = append(order, p)
		}
	}
	out := make([]ZipPhoto, 0, len(order)+1)
	if c := reviewCode(r); c != "" {
		out = append(out, ZipPhoto{Photo: Photo{ContentType: blocks.SponsorCodeType}, Name: blocks.SponsorCodeFile, Data: []byte(c)})
	} else if sp.hasBanner() {
		out = append(out, ZipPhoto{Photo: Photo{ObjectKey: *sp.BannerObjectKey, ContentType: *sp.BannerContentType}, Name: sp.bannerFile()})
	}
	for i, p := range order {
		out = append(out, ZipPhoto{Photo: p, Name: FileName(i+1, p.OriginalName, p.ContentType)})
	}
	return out, nil
}

/*
WriteZip streams the photos into a zip on w, one at a time from the bucket and stored without
compression (photos do not shrink). A photo the bucket does not have is left out and its name
written to MissingFile at the end. Any other error stops the zip half-written; the caller has
already sent the headers, so it must break the response. The log names the review and counts only.
*/
func (s *Service) WriteZip(ctx context.Context, id string, photos []ZipPhoto, w io.Writer) error {
	zw := zip.NewWriter(w)
	var missing []string
	for _, p := range photos {
		if err := s.addToZip(ctx, zw, p); errors.Is(err, objectstore.ErrNotFound) {
			missing = append(missing, p.Name)
		} else if err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: MissingFile, Method: zip.Store, Modified: now()})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, strings.Join(missing, "\n")+"\n"); err != nil {
			return err
		}
		slog.WarnContext(ctx, "[Service] 버킷에 없는 사진을 빼고 zip을 만듦", "reviewId", id, "missing", len(missing))
	}
	if err := zw.Close(); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[Service] 사진 zip 내려줌", "reviewId", id, "count", len(photos)-len(missing))
	return nil
}

func (s *Service) addToZip(ctx context.Context, zw *zip.Writer, p ZipPhoto) error {
	if p.Data != nil {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: p.Name, Method: zip.Store, Modified: now()})
		if err != nil {
			return err
		}
		_, err = f.Write(p.Data)
		return err
	}
	rc, _, err := s.files.Open(ctx, p.ObjectKey)
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := zw.CreateHeader(&zip.FileHeader{Name: p.Name, Method: zip.Store, Modified: now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(f, rc)
	return err
}
