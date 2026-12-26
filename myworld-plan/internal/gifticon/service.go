// Package gifticon is a calendar's shared box of gifticon images. Every member of the calendar
// can see, add, edit, mark as used and delete any of them; others get PLAN002, as with day
// photos. The files live in object storage under plan/gifticons/<calendarId>/<id>/ and are
// served back through this service after the same membership check, never from a public bucket
// URL. Titles and image contents are never logged: a gifticon spends like money.
package gifticon

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/authclient"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/objectstore"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
)

// Limits of the box.
const (
	MaxTitleLength = 100
	// MaxUnused is how many unused gifticons one calendar keeps.
	MaxUnused = 500
)

// Gifticon is one pl_gifticons row. UsedBy and UsedDt are set only while UsedYn is Y.
type Gifticon struct {
	ID           string
	CalendarID   string
	UploaderID   string
	Title        *string
	ExpireDate   *time.Time
	ContentType  string
	ByteSize     int64
	Width        int
	Height       int
	ImageVersion int
	UsedYn       string
	UsedBy       *string
	UsedDt       *time.Time
	CreateDt     time.Time
}

// Response is one gifticon as the list shows it. The names are what the calendar shows for the
// members; the image paths are .../gifticons/{id}/thumbnail and .../original.
type Response struct {
	ID           string          `json:"id"`
	Title        *string         `json:"title"`
	ExpireDate   *jtime.Date     `json:"expireDate"`
	UploaderName string          `json:"uploaderName"`
	CreateDt     *jtime.DateTime `json:"createDt"`
	UsedYn       string          `json:"usedYn"`
	UsedByName   *string         `json:"usedByName"`
	UsedDt       *jtime.DateTime `json:"usedDt"`
	Width        int             `json:"width"`
	Height       int             `json:"height"`
	ImageVersion int             `json:"imageVersion"`
}

// Page is one page of the list. NextCursor is null on the last page.
type Page struct {
	Gifticons  []Response `json:"gifticons"`
	NextCursor *string    `json:"nextCursor"`
}

// Details are the fields a member types.
type Details struct {
	Title      *string
	ExpireDate *time.Time
}

// NewDetails trims the title; a blank one is none, one over MaxTitleLength is PLAN052.
func NewDetails(title *string, expireDate *time.Time) (Details, error) {
	d := Details{ExpireDate: expireDate}
	if platform.Blank(title) {
		return d, nil
	}
	trimmed := strings.TrimSpace(*title)
	if utf8.RuneCountInString(trimmed) > MaxTitleLength {
		return Details{}, planerr.New(planerr.GifticonTitleTooLong, MaxTitleLength)
	}
	d.Title = &trimmed
	return d, nil
}

// File is stored image bytes with their type.
type File struct {
	Data        []byte
	ContentType string
}

/* Storage keys: one folder per calendar (removed whole with the calendar), per gifticon, per image version. */
func calendarPrefix(calendarID string) string { return "plan/gifticons/" + calendarID + "/" }

func prefix(g Gifticon) string { return calendarPrefix(g.CalendarID) + g.ID + "/" }

func versionPrefix(g Gifticon) string { return prefix(g) + "v" + strconv.Itoa(g.ImageVersion) + "/" }

func fileKey(g Gifticon, kind string) string { return versionPrefix(g) + kind }

// Service holds the gifticon rules.
type Service struct {
	pool  *pgxpool.Pool
	store objectstore.Store
	auth  *authclient.Client
}

func NewService(pool *pgxpool.Pool, store objectstore.Store, auth *authclient.Client) *Service {
	return &Service{pool: pool, store: store, auth: auth}
}

// List returns one page: the unused ones by the nearest expiry (none last), the used ones by the
// latest use, or both parts in that order.
func (s *Service) List(ctx context.Context, calendarID string, q ListQuery, userID string) (Page, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return Page{}, err
	}
	var rows []Gifticon
	var err error
	inUsed := q.After != nil && q.After.UsedYn == UsedYes
	if q.Used != UsedYes && !inUsed {
		if rows, err = unusedRows(ctx, s.pool, calendarID, q.After, q.Limit+1); err != nil {
			return Page{}, err
		}
	}
	if q.Used != UsedNo && len(rows) <= q.Limit {
		var after *Cursor
		if inUsed {
			after = q.After
		}
		used, err := usedRows(ctx, s.pool, calendarID, after, q.Limit+1-len(rows))
		if err != nil {
			return Page{}, err
		}
		rows = append(rows, used...)
	}
	rows, next := cut(rows, q.Limit)
	out, err := s.responses(ctx, calendarID, rows)
	return Page{Gifticons: out, NextCursor: next}, err
}

/* responses looks each person's name up once, however many gifticons they added or used. */
func (s *Service) responses(ctx context.Context, calendarID string, rows []Gifticon) ([]Response, error) {
	nicknames, err := calendar.Nicknames(ctx, s.pool, []string{calendarID})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	name := func(userID string) string {
		if _, ok := names[userID]; !ok {
			nickname := nicknames[calendarID+"|"+userID]
			names[userID] = s.auth.DisplayName(ctx, userID, &nickname)
		}
		return names[userID]
	}
	out := make([]Response, 0, len(rows))
	for _, g := range rows {
		created := g.CreateDt
		x := Response{ID: g.ID, Title: g.Title, ExpireDate: jtime.DatePtr(g.ExpireDate), UploaderName: name(g.UploaderID),
			CreateDt: jtime.DateTimePtr(&created), UsedYn: g.UsedYn, UsedDt: jtime.DateTimePtr(g.UsedDt),
			Width: g.Width, Height: g.Height, ImageVersion: g.ImageVersion}
		if g.UsedBy != nil {
			x.UsedByName = platform.Ptr(name(*g.UsedBy))
		}
		out = append(out, x)
	}
	return out, nil
}

func (s *Service) response(ctx context.Context, g Gifticon) (Response, error) {
	out, err := s.responses(ctx, g.CalendarID, []Gifticon{g})
	if err != nil {
		return Response{}, err
	}
	return out[0], nil
}

// Upload checks the image with the day photo rules, stores it with its thumbnail and adds it to
// the box, unused. An upload whose key (nil for none) the user has already stored in this calendar
// adds nothing and returns the stored gifticon, also when the box is full by now.
func (s *Service) Upload(ctx context.Context, calendarID string, d Details, data []byte, uploadKey *string, userID string) (Response, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return Response{}, err
	}
	stored, err := findUploaded(ctx, s.pool, calendarID, userID, uploadKey)
	if err != nil {
		return Response{}, err
	}
	if stored != nil {
		return s.alreadyStored(ctx, *stored)
	}
	img, err := dayphoto.Check(ctx, data)
	if err != nil {
		return Response{}, err
	}
	g := Gifticon{ID: platform.NewID(), CalendarID: calendarID, UploaderID: userID, Title: d.Title, ExpireDate: d.ExpireDate,
		ContentType: img.ContentType, ByteSize: int64(len(img.Data)), Width: img.Width, Height: img.Height,
		ImageVersion: 1, UsedYn: UsedNo, CreateDt: platform.Now()}
	err = dayphoto.StoreNew(ctx, s.pool, s.store, versionPrefix(g), img, func(tx platform.DB) error {
		if err := enter(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		/* The box is locked for the whole calendar, so nobody can store the key between this and the insert. */
		if stored, err = findUploaded(ctx, tx, calendarID, userID, uploadKey); err != nil {
			return err
		}
		if stored != nil {
			return dayphoto.ErrAlreadyStored
		}
		if err := requireRoom(ctx, tx, calendarID); err != nil {
			return err
		}
		return insert(ctx, tx, g, uploadKey, userID)
	})
	if errors.Is(err, dayphoto.ErrAlreadyStored) {
		return s.alreadyStored(ctx, *stored)
	}
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[GifticonService] 기프티콘 등록", "calendarId", calendarID, "gifticonId", g.ID, "operator", userID)
	return s.response(ctx, g)
}

func (s *Service) alreadyStored(ctx context.Context, g Gifticon) (Response, error) {
	slog.InfoContext(ctx, "[GifticonService] 이미 저장된 기프티콘 올리기", "calendarId", g.CalendarID, "gifticonId", g.ID, "operator", g.UploaderID)
	return s.response(ctx, g)
}

/* enter opens a change to the calendar's box: membership, the calendar held, then the box locked. */
func enter(ctx context.Context, tx platform.DB, calendarID, userID string) error {
	if _, err := calendar.RequireMembership(ctx, tx, calendarID, userID); err != nil {
		return err
	}
	if err := calendar.Hold(ctx, tx, calendarID); err != nil {
		return err
	}
	return lockBox(ctx, tx, calendarID)
}

/* requireRoom refuses one more unused gifticon when the box is full (PLAN053). */
func requireRoom(ctx context.Context, tx platform.DB, calendarID string) error {
	n, err := countUnused(ctx, tx, calendarID)
	if err == nil && n >= MaxUnused {
		return planerr.New(planerr.GifticonLimitReached, MaxUnused)
	}
	return err
}

/* change runs fn on the locked gifticon and returns what fn left of it. */
func (s *Service) change(ctx context.Context, calendarID, id, userID string, fn func(tx platform.DB, g *Gifticon) error) (Gifticon, error) {
	var g Gifticon
	err := platform.InTx(ctx, s.pool, func(tx platform.DB) error {
		if err := enter(ctx, tx, calendarID, userID); err != nil {
			return err
		}
		var err error
		if g, err = find(ctx, tx, calendarID, id); err != nil {
			return err
		}
		return fn(tx, &g)
	})
	return g, err
}

// Update replaces the title and the expiry; a missing one is cleared.
func (s *Service) Update(ctx context.Context, calendarID, id string, d Details, userID string) (Response, error) {
	g, err := s.change(ctx, calendarID, id, userID, func(tx platform.DB, g *Gifticon) error {
		g.Title, g.ExpireDate = d.Title, d.ExpireDate
		return update(ctx, tx, *g, userID, platform.Now())
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[GifticonService] 기프티콘 수정", "calendarId", calendarID, "gifticonId", id, "operator", userID)
	return s.response(ctx, g)
}

// SetUsed marks the gifticon as used by this member now, or takes the mark back. One already in
// that state stays as it is, so the first member who marked it stays on record. Taking the mark
// back needs room among the unused ones.
func (s *Service) SetUsed(ctx context.Context, calendarID, id string, used bool, userID string) (Response, error) {
	usedYn := UsedNo
	if used {
		usedYn = UsedYes
	}
	g, err := s.change(ctx, calendarID, id, userID, func(tx platform.DB, g *Gifticon) error {
		if g.UsedYn == usedYn {
			return nil
		}
		now := platform.Now()
		g.UsedYn, g.UsedBy, g.UsedDt = usedYn, nil, nil
		if used {
			g.UsedBy, g.UsedDt = &userID, &now
		} else if err := requireRoom(ctx, tx, calendarID); err != nil {
			return err
		}
		return update(ctx, tx, *g, userID, now)
	})
	if err != nil {
		return Response{}, err
	}
	slog.InfoContext(ctx, "[GifticonService] 기프티콘 사용 표시", "calendarId", calendarID, "gifticonId", id, "usedYn", usedYn, "operator", userID)
	return s.response(ctx, g)
}

// Delete removes the gifticon; its files go after the commit.
func (s *Service) Delete(ctx context.Context, calendarID, id, userID string) error {
	g, err := s.change(ctx, calendarID, id, userID, func(tx platform.DB, g *Gifticon) error { return remove(ctx, tx, g.ID) })
	if err != nil {
		return err
	}
	s.removeFiles(ctx, prefix(g))
	slog.InfoContext(ctx, "[GifticonService] 기프티콘 삭제", "calendarId", calendarID, "gifticonId", id, "operator", userID)
	return nil
}

// Image reads the original or the thumbnail (dayphoto.KindOriginal, KindThumbnail) for a member.
func (s *Service) Image(ctx context.Context, calendarID, id, kind, userID string) (File, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return File{}, err
	}
	g, err := find(ctx, s.pool, calendarID, id)
	if err != nil {
		return File{}, err
	}
	data, err := s.store.Get(ctx, fileKey(g, kind))
	if errors.Is(err, objectstore.ErrNotFound) {
		slog.WarnContext(ctx, "[GifticonService] 행은 있는데 파일이 없음", "gifticonId", id, "kind", kind)
		return File{}, planerr.New(planerr.GifticonNotFound)
	}
	if err != nil {
		return File{}, err
	}
	if kind == dayphoto.KindThumbnail {
		return File{Data: data, ContentType: dayphoto.ThumbnailType}, nil
	}
	return File{Data: data, ContentType: g.ContentType}, nil
}

// RemoveCalendar deletes every stored gifticon file of a calendar, as calendar.Files asks.
func (s *Service) RemoveCalendar(ctx context.Context, calendarID string) {
	s.removeFiles(ctx, calendarPrefix(calendarID))
}

func (s *Service) removeFiles(ctx context.Context, prefix string) {
	if err := s.store.DeletePrefix(context.WithoutCancel(ctx), prefix); err != nil {
		slog.ErrorContext(ctx, "[GifticonService] 스토리지 파일 삭제 실패", "prefix", prefix, "error", err)
	}
}
