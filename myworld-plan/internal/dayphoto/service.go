// Package dayphoto is the photos of a calendar date. Every member of the calendar can add,
// replace, delete and pick the cover of any photo there; others get PLAN002, as with events.
// The files live in object storage under plan/day-photos/<calendarId>/<date>/<photoId>/ and
// are served back through this service after the same membership check, never from a public
// bucket URL. Every change writes a pl_day_photo_logs row.
package dayphoto

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/queryrange"
)

// MaxLogs is how many history rows one date shows, newest first.
const MaxLogs = 100

// File kinds served for a photo.
const (
	KindOriginal  = "original"
	KindThumbnail = "thumbnail"
)

// PhotoResponse is one photo as the date screen shows it. The URLs carry the image version,
// so a replaced photo gets a new URL and the old one can be cached for good.
type PhotoResponse struct {
	ID           string          `json:"id"`
	CalendarID   string          `json:"calendarId"`
	Date         jtime.Date      `json:"date"`
	UploaderID   string          `json:"uploaderId"`
	CoverYn      string          `json:"coverYn"`
	ContentType  string          `json:"contentType"`
	ByteSize     int64           `json:"byteSize"`
	Width        int             `json:"width"`
	Height       int             `json:"height"`
	ImageURL     string          `json:"imageUrl"`
	ThumbnailURL string          `json:"thumbnailUrl"`
	CreateDt     *jtime.DateTime `json:"createDt"`
}

// CoverResponse is one date of the month view: how many photos and the cover's thumbnail.
type CoverResponse struct {
	Date              jtime.Date `json:"date"`
	PhotoCount        int        `json:"photoCount"`
	CoverPhotoID      *string    `json:"coverPhotoId"`
	CoverThumbnailURL *string    `json:"coverThumbnailUrl"`
}

// LogResponse is one history row; actionName comes from pl_day_photo_actions.
type LogResponse struct {
	ID         string          `json:"id"`
	PhotoID    string          `json:"photoId"`
	Action     string          `json:"action"`
	ActionName string          `json:"actionName"`
	ActorID    string          `json:"actorId"`
	CreateDt   *jtime.DateTime `json:"createDt"`
}

// File is stored image bytes with what the response headers need.
type File struct {
	Data        []byte
	ContentType string
	Version     int
}

func fileURL(calendarID, photoID, kind string, version int) string {
	return "/api/v1/plan/calendars/" + calendarID + "/photos/" + photoID + "/" + kind + "?v=" + strconv.Itoa(version)
}

func responseOf(p Photo) PhotoResponse {
	created := p.CreateDt
	return PhotoResponse{ID: p.ID, CalendarID: p.CalendarID, Date: jtime.Date(p.Date), UploaderID: p.UploaderID, CoverYn: p.CoverYn,
		ContentType: p.ContentType, ByteSize: p.ByteSize, Width: p.Width, Height: p.Height,
		ImageURL:     fileURL(p.CalendarID, p.ID, KindOriginal, p.ImageVersion),
		ThumbnailURL: fileURL(p.CalendarID, p.ID, KindThumbnail, p.ImageVersion),
		CreateDt:     jtime.DateTimePtr(&created)}
}

func coverOf(calendarID string, date time.Time, count int, coverID *string, version *int) CoverResponse {
	out := CoverResponse{Date: jtime.Date(date), PhotoCount: count, CoverPhotoID: coverID}
	if coverID != nil && version != nil {
		out.CoverThumbnailURL = platform.Ptr(fileURL(calendarID, *coverID, KindThumbnail, *version))
	}
	return out
}

/* Storage keys: one folder per calendar (removed whole with the calendar), per photo, per image version. */
func calendarPrefix(calendarID string) string { return "plan/day-photos/" + calendarID + "/" }

func photoPrefix(p Photo) string {
	return calendarPrefix(p.CalendarID) + jtime.FormatDate(p.Date) + "/" + p.ID + "/"
}

func versionPrefix(p Photo) string { return photoPrefix(p) + "v" + strconv.Itoa(p.ImageVersion) + "/" }

func fileKey(p Photo, kind string) string { return versionPrefix(p) + kind }

// Service holds the day photo rules.
type Service struct {
	pool        *pgxpool.Pool
	store       objectstore.Store
	nextVersion func(version int) int
}

func NewService(pool *pgxpool.Pool, store objectstore.Store) *Service {
	return &Service{pool: pool, store: store, nextVersion: nextVersion}
}

// List returns the date's photos, oldest first, with the cover flagged.
func (s *Service) List(ctx context.Context, calendarID string, date time.Time, userID string) ([]PhotoResponse, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return nil, err
	}
	day, err := loadDay(ctx, s.pool, calendarID, date)
	if err != nil {
		return nil, err
	}
	out := make([]PhotoResponse, 0, len(day))
	for _, p := range day {
		out = append(out, responseOf(p))
	}
	return out, nil
}

// Upload checks the image, stores it with its thumbnail and adds it to the date. The first
// photo of a date becomes its cover. An upload whose key (nil for none) the user has already stored
// in this calendar adds nothing and returns the stored photo.
func (s *Service) Upload(ctx context.Context, calendarID string, date time.Time, data []byte, uploadKey *string, userID string) (PhotoResponse, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return PhotoResponse{}, err
	}
	stored, err := findUploaded(ctx, s.pool, calendarID, userID, uploadKey)
	if err != nil {
		return PhotoResponse{}, err
	}
	if stored != nil {
		return alreadyStored(ctx, *stored), nil
	}
	img, err := Check(ctx, data)
	if err != nil {
		return PhotoResponse{}, err
	}
	p := Photo{ID: newID(), CalendarID: calendarID, Date: jtime.DateOf(date), UploaderID: userID,
		ContentType: img.ContentType, ByteSize: int64(len(img.Data)), Width: img.Width, Height: img.Height,
		ImageVersion: 1, CreateDt: platform.Now()}
	err = StoreNew(ctx, s.pool, s.store, versionPrefix(p), img, func(tx platform.DB) error {
		if _, err := calendar.RequireMembership(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		if err := calendar.Hold(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := lockDay(ctx, tx, calendarID, p.Date); err != nil {
			return err
		}
		day, err := loadDay(ctx, tx, calendarID, p.Date)
		if err != nil {
			return err
		}
		p.CoverYn = day.NewPhotoCoverYn()
		/* The day's lock does not stop the same upload on another date; the insert does. It goes round
		   again only when the photo that took the key was deleted before it could be read. */
		for added := false; !added; {
			if stored, err = findUploaded(ctx, tx, calendarID, userID, uploadKey); err != nil {
				return err
			}
			if stored != nil {
				return ErrAlreadyStored
			}
			if added, err = insertPhoto(ctx, tx, p, uploadKey, userID); err != nil {
				return err
			}
		}
		return insertLog(ctx, tx, p, ActionUpload, userID, p.CreateDt)
	})
	if errors.Is(err, ErrAlreadyStored) {
		return alreadyStored(ctx, *stored), nil
	}
	if err != nil {
		return PhotoResponse{}, err
	}
	slog.InfoContext(ctx, "[DayPhotoService] 사진 등록", "calendarId", calendarID, "photoId", p.ID, "cover", p.CoverYn, "operator", userID)
	return responseOf(p), nil
}

func alreadyStored(ctx context.Context, p Photo) PhotoResponse {
	slog.InfoContext(ctx, "[DayPhotoService] 이미 저장된 사진 올리기", "calendarId", p.CalendarID, "photoId", p.ID, "operator", p.UploaderID)
	return responseOf(p)
}

/* maxVersionStep is how far one replace can move the image version, which is an integer column. */
const maxVersionStep = 1_000_000

/* replaceRetries is how many times a replace starts over when another one of the same photo got ahead of it. */
const replaceRetries = 3

/* errOvertaken ends a replace's transaction when the row already has its version or a later one. */
var errOvertaken = errors.New("dayphoto: the photo already has this image version or a later one")

/*
 * nextVersion is random, not version+1: two replaces of one photo that overlap would otherwise store
 * their files under the same version, and so the same keys, and mix their images.
 */
func nextVersion(version int) int { return version + 1 + rand.IntN(maxVersionStep) }

// PickVersions sets how Replace picks the version after the one it read. Tests use it to choose
// the versions of replaces that overlap.
func (s *Service) PickVersions(next func(version int) int) { s.nextVersion = next }

// Replace swaps the photo's image. The new version is stored under its own keys before the
// transaction begins, so a failure leaves the old image and row as they were. Of two replaces
// that overlap, the one that ends last stays, and the photo's version only ever goes up: a replace
// that finds its version is not above the row's starts over, and answers PLAN055 when that
// happens replaceRetries times more.
func (s *Service) Replace(ctx context.Context, calendarID, photoID string, data []byte, userID string) (PhotoResponse, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return PhotoResponse{}, err
	}
	img, err := Check(ctx, data)
	if err != nil {
		return PhotoResponse{}, err
	}
	for try := 0; ; try++ {
		out, err := s.replaceOnce(ctx, calendarID, photoID, img, userID)
		if !errors.Is(err, errOvertaken) {
			return out, err
		}
		if try == replaceRetries {
			slog.WarnContext(ctx, "[DayPhotoService] 사진 교체가 다른 교체에 계속 밀림", "calendarId", calendarID, "photoId", photoID, "operator", userID)
			return PhotoResponse{}, planerr.New(planerr.UploadsBusy)
		}
	}
}

/* replaceOnce is one try of Replace, from reading the row; errOvertaken when the row's version was not below the new one. */
func (s *Service) replaceOnce(ctx context.Context, calendarID, photoID string, img Image, userID string) (PhotoResponse, error) {
	p, err := findPhoto(ctx, s.pool, calendarID, photoID)
	if err != nil {
		return PhotoResponse{}, err
	}
	p.ContentType, p.ByteSize, p.Width, p.Height = img.ContentType, int64(len(img.Data)), img.Width, img.Height
	p.ImageVersion = s.nextVersion(p.ImageVersion)
	var old Photo
	recorded := false
	err = putImage(ctx, s.store, versionPrefix(p), img)
	if err == nil {
		err = platform.InTx(ctx, s.pool, func(tx platform.DB) error {
			if _, err := calendar.RequireMembership(ctx, tx, calendarID, userID); err != nil {
				return err
			}
			if err := lockDay(ctx, tx, calendarID, p.Date); err != nil {
				return err
			}
			/* Read again: the photo may have been replaced or deleted, or its cover moved, meanwhile. */
			if old, err = findPhoto(ctx, tx, calendarID, photoID); err != nil {
				return err
			}
			if old.ImageVersion >= p.ImageVersion {
				return errOvertaken
			}
			p.CoverYn = old.CoverYn
			if err := calendar.Hold(ctx, tx, calendarID); err != nil {
				return err
			}
			now := platform.Now()
			if err := updateImage(ctx, tx, p, userID, now); err != nil {
				return err
			}
			err := insertLog(ctx, tx, p, ActionReplace, userID, now)
			recorded = err == nil
			return err
		})
	}
	switch {
	case err == nil:
		s.removeFiles(ctx, versionPrefix(old))
		slog.InfoContext(ctx, "[DayPhotoService] 사진 교체", "calendarId", calendarID, "photoId", photoID, "version", p.ImageVersion, "operator", userID)
		return responseOf(p), nil
	case recorded:
		s.undoReplace(ctx, old, p)
	case errors.Is(err, errOvertaken) && old.ImageVersion == p.ImageVersion:
		/* The row has this version, so the folder is the one it shows: it stays. */
	default:
		removeUnfinished(ctx, s.store, versionPrefix(p))
	}
	return PhotoResponse{}, err
}

/*
 * undoReplace clears up after a replace whose commit failed, which may have gone through after all.
 * It takes the date's lock again, which waits for that transaction to end, and reads the row: when
 * the row has the new version, the old one's files go, otherwise the new one's. When it cannot find
 * out, all files stay.
 */
func (s *Service) undoReplace(ctx context.Context, old, p Photo) {
	undo, cancel := undoContext(ctx)
	defer cancel()
	unused := p
	err := platform.InTx(undo, s.pool, func(tx platform.DB) error {
		if err := lockDay(undo, tx, p.CalendarID, p.Date); err != nil {
			return err
		}
		day, err := loadDay(undo, tx, p.CalendarID, p.Date)
		if err != nil {
			return err
		}
		if now, err := day.Find(p.ID); err == nil && now.ImageVersion == p.ImageVersion {
			unused = old
		}
		return nil
	})
	if err == nil {
		err = s.store.DeletePrefix(undo, versionPrefix(unused))
	}
	if err != nil {
		slog.ErrorContext(ctx, "[DayPhotoService] 바꾸다 만 파일 삭제 실패", "prefix", versionPrefix(unused), "error", err)
	}
}

// SetCover makes the photo its date's cover and returns the date's photos.
func (s *Service) SetCover(ctx context.Context, calendarID string, date time.Time, photoID, userID string) ([]PhotoResponse, error) {
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if _, err := calendar.RequireMembership(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		if err := calendar.Hold(ctx, tx, calendarID); err != nil {
			return err
		}
		if err := lockDay(ctx, tx, calendarID, date); err != nil {
			return err
		}
		day, err := loadDay(ctx, tx, calendarID, date)
		if err != nil {
			return err
		}
		changed, err := day.SetCover(photoID)
		if err != nil || !changed {
			return err
		}
		p, _ := day.Find(photoID)
		now := platform.Now()
		if err := moveCover(ctx, tx, calendarID, date, photoID, userID, now); err != nil {
			return err
		}
		return insertLog(ctx, tx, p, ActionCover, userID, now)
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "[DayPhotoService] 대표사진 지정", "calendarId", calendarID, "photoId", photoID, "operator", userID)
	return s.List(ctx, calendarID, date, userID)
}

// Delete removes the photo, under the same rules as DeleteMany.
func (s *Service) Delete(ctx context.Context, calendarID, photoID, userID string) error {
	return s.DeleteMany(ctx, calendarID, []string{photoID}, userID)
}

// DeleteMany removes the photos in one transaction: all of them, or none (PLAN045) when one is
// not in this calendar. When a date loses its cover, the oldest photo left there becomes the
// cover (logged as a COVER change by the same member). The files go after the commit. photoIDs
// has no repeats.
func (s *Service) DeleteMany(ctx context.Context, calendarID string, photoIDs []string, userID string) error {
	var deleted []Photo
	err := platform.InTxRetry(ctx, s.pool, func(tx platform.DB) error {
		deleted = nil
		if _, err := calendar.RequireMembership(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		if err := calendar.Hold(ctx, tx, calendarID); err != nil {
			return err
		}
		/* Oldest date first, so two bulk deletes take the day locks in the same order and cannot deadlock. */
		dates, err := photoDates(ctx, tx, calendarID, photoIDs)
		if err != nil {
			return err
		}
		for _, date := range dates {
			gone, err := deleteFromDay(ctx, tx, calendarID, date, photoIDs, userID)
			if err != nil {
				return err
			}
			deleted = append(deleted, gone...)
		}
		if len(deleted) != len(photoIDs) {
			return planerr.New(planerr.DayPhotoNotFound)
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.removePhotoFiles(ctx, deleted)
	slog.InfoContext(ctx, "[DayPhotoService] 사진 삭제", "calendarId", calendarID, "count", len(deleted), "photoIds", photoIDs, "operator", userID)
	return nil
}

/* deleteFromDay locks the date, deletes those of photoIDs that are on it, logs each and moves the cover when it went. */
func deleteFromDay(ctx context.Context, tx platform.DB, calendarID string, date time.Time, photoIDs []string, userID string) ([]Photo, error) {
	if err := lockDay(ctx, tx, calendarID, date); err != nil {
		return nil, err
	}
	day, err := loadDay(ctx, tx, calendarID, date)
	if err != nil {
		return nil, err
	}
	var gone []Photo
	for _, p := range day {
		if slices.Contains(photoIDs, p.ID) {
			gone = append(gone, p)
		}
	}
	next := day.CoverAfterDelete(photoIDs...)
	now := platform.Now()
	if err := deletePhotos(ctx, tx, photoIDsOf(gone)); err != nil {
		return nil, err
	}
	for _, p := range gone {
		if err := insertLog(ctx, tx, p, ActionDelete, userID, now); err != nil {
			return nil, err
		}
	}
	if next == "" {
		return gone, nil
	}
	np, err := day.Find(next)
	if err != nil {
		return nil, err
	}
	if err := moveCover(ctx, tx, calendarID, date, next, userID, now); err != nil {
		return nil, err
	}
	return gone, insertLog(ctx, tx, np, ActionCover, userID, now)
}

func photoIDsOf(photos []Photo) []string {
	out := make([]string, 0, len(photos))
	for _, p := range photos {
		out = append(out, p.ID)
	}
	return out
}

// Covers lists the dates from..to that have photos, with the count and cover thumbnail, for
// the month view. The range rule is the events' (PLAN043, PLAN044).
func (s *Service) Covers(ctx context.Context, calendarID string, from, to *time.Time, userID string) ([]CoverResponse, error) {
	if err := queryrange.Check(from, to); err != nil {
		return nil, err
	}
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return nil, err
	}
	out, err := covers(ctx, s.pool, calendarID, jtime.DateOf(*from), jtime.DateOf(*to))
	return platform.NonNil(out), err
}

// Logs returns the date's latest MaxLogs changes, newest first.
func (s *Service) Logs(ctx context.Context, calendarID string, date time.Time, userID string) ([]LogResponse, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return nil, err
	}
	out, err := logs(ctx, s.pool, calendarID, date, MaxLogs)
	return platform.NonNil(out), err
}

// Image reads the photo's original or thumbnail for a member.
func (s *Service) Image(ctx context.Context, calendarID, photoID, kind, userID string) (File, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return File{}, err
	}
	p, err := findPhoto(ctx, s.pool, calendarID, photoID)
	if err != nil {
		return File{}, err
	}
	data, err := s.store.Get(ctx, fileKey(p, kind))
	if errors.Is(err, objectstore.ErrNotFound) {
		slog.WarnContext(ctx, "[DayPhotoService] 행은 있는데 파일이 없음", "photoId", photoID, "kind", kind)
		return File{}, planerr.New(planerr.DayPhotoNotFound)
	}
	if err != nil {
		return File{}, err
	}
	ct := p.ContentType
	if kind == KindThumbnail {
		ct = ThumbnailType
	}
	return File{Data: data, ContentType: ct, Version: p.ImageVersion}, nil
}

// RemoveCalendar deletes every stored file of a calendar. calendar.Service and the withdrawal
// cleanup call it after the calendar's rows are committed away; a failure is logged and
// leaves only unreachable files behind.
func (s *Service) RemoveCalendar(ctx context.Context, calendarID string) {
	s.removeFiles(ctx, calendarPrefix(calendarID))
}

func (s *Service) removeFiles(ctx context.Context, prefix string) {
	if err := s.store.DeletePrefix(context.WithoutCancel(ctx), prefix); err != nil {
		slog.ErrorContext(ctx, "[DayPhotoService] 스토리지 파일 삭제 실패", "prefix", prefix, "error", err)
	}
}

/* fileRemovers is how many photos' files a bulk delete removes at once: each takes a few storage calls. */
const fileRemovers = 8

func (s *Service) removePhotoFiles(ctx context.Context, photos []Photo) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, fileRemovers)
	for _, p := range photos {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			s.removeFiles(ctx, photoPrefix(p))
		})
	}
	wg.Wait()
}
