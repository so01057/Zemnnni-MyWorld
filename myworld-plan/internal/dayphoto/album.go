package dayphoto

import (
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Page sizes of the album list, and how many photos one bulk delete takes.
const (
	DefaultAlbumLimit = 60
	MaxAlbumLimit     = 120
	MaxBulkDelete     = 100
)

// AlbumPhoto is one photo of the album list. The image paths are the ones PhotoResponse
// carries: .../photos/{id}/thumbnail?v={imageVersion}.
type AlbumPhoto struct {
	ID           string          `json:"id"`
	PhotoDate    jtime.Date      `json:"photoDate"`
	UploaderID   string          `json:"uploaderId"`
	CreateDt     *jtime.DateTime `json:"createDt"`
	Width        int             `json:"width"`
	Height       int             `json:"height"`
	ImageVersion int             `json:"imageVersion"`
	CoverYn      string          `json:"coverYn"`
}

// AlbumPage is one page of the album, newest date first. NextCursor is null on the last page.
type AlbumPage struct {
	Photos     []AlbumPhoto `json:"photos"`
	NextCursor *string      `json:"nextCursor"`
}

// MonthCount is a month that has photos ("2026-12") and how many.
type MonthCount struct {
	Month string `json:"month"`
	Count int    `json:"count"`
}

// Cursor is the last photo of a page. The next page starts right after it in the album's
// order; the ID breaks ties between photos of one date uploaded at the same moment.
type Cursor struct {
	Date     time.Time
	CreateDt time.Time
	ID       string
}

const cursorTimeLayout = "2006-01-02T15:04:05.000000"

// String is the opaque value the client sends back.
func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(jtime.FormatDate(c.Date) + "|" + c.CreateDt.Format(cursorTimeLayout) + "|" + c.ID))
}

// ParseCursor reads a value String made; anything else is COMMON400.
func ParseCursor(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, response.ErrInvalidRequest
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || !validID(parts[2]) {
		return Cursor{}, response.ErrInvalidRequest
	}
	date, dateErr := jtime.ParseDate(parts[0])
	created, createdErr := time.ParseInLocation(cursorTimeLayout, parts[1], time.UTC)
	if dateErr != nil || createdErr != nil {
		return Cursor{}, response.ErrInvalidRequest
	}
	return Cursor{Date: date, CreateDt: created, ID: parts[2]}, nil
}

/* validID accepts what a photo ID can be: up to 26 ASCII letters and digits. */
func validID(s string) bool {
	if s == "" || len(s) > 26 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

/* parseLimit is the page size: the default when absent, COMMON400 outside 1..MaxAlbumLimit. */
func parseLimit(s *string) (int, error) {
	if s == nil {
		return DefaultAlbumLimit, nil
	}
	n, err := strconv.Atoi(*s)
	if err != nil || n < 1 || n > MaxAlbumLimit {
		return 0, response.ErrInvalidRequest
	}
	return n, nil
}

/* albumPage cuts rows read with limit+1: the extra row only says that another page follows. */
func albumPage(rows []Photo, limit int) AlbumPage {
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next = platform.Ptr(Cursor{Date: last.Date, CreateDt: last.CreateDt, ID: last.ID}.String())
	}
	out := AlbumPage{Photos: make([]AlbumPhoto, 0, len(rows)), NextCursor: next}
	for _, p := range rows {
		created := p.CreateDt
		out.Photos = append(out.Photos, AlbumPhoto{ID: p.ID, PhotoDate: jtime.Date(p.Date), UploaderID: p.UploaderID,
			CreateDt: jtime.DateTimePtr(&created), Width: p.Width, Height: p.Height, ImageVersion: p.ImageVersion, CoverYn: p.CoverYn})
	}
	return out
}

/* bulkIDs drops repeats; none, more than MaxBulkDelete, or a value that cannot be an ID is COMMON400. */
func bulkIDs(ids []string) ([]string, error) {
	if len(ids) == 0 || len(ids) > MaxBulkDelete {
		return nil, response.ErrInvalidRequest
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !validID(id) {
			return nil, response.ErrInvalidRequest
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// Album returns one page of the calendar's photos: newest date first, and within a date the
// latest upload first. after is nil for the first page.
func (s *Service) Album(ctx context.Context, calendarID string, after *Cursor, limit int, userID string) (AlbumPage, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return AlbumPage{}, err
	}
	rows, err := albumRows(ctx, s.pool, calendarID, after, limit+1)
	if err != nil {
		return AlbumPage{}, err
	}
	return albumPage(rows, limit), nil
}

// Months lists the months that have photos with their counts, latest first.
func (s *Service) Months(ctx context.Context, calendarID, userID string) ([]MonthCount, error) {
	if _, err := calendar.RequireMembership(ctx, s.pool, calendarID, userID); err != nil {
		return nil, err
	}
	out, err := monthCounts(ctx, s.pool, calendarID)
	return platform.NonNil(out), err
}

/* mountAlbum adds the calendar-wide routes: the album list, its months and the bulk delete. */
func (h *Handler) mountAlbum(r chi.Router) {
	r.Get("/{id}/photos", func(w http.ResponseWriter, r *http.Request) {
		limit, err := parseLimit(web.QueryString(r, "limit"))
		if err != nil {
			web.Reply(w, r, nil, err)
			return
		}
		var after *Cursor
		if v := web.QueryString(r, "cursor"); v != nil && *v != "" {
			c, err := ParseCursor(*v)
			if err != nil {
				web.Reply(w, r, nil, err)
				return
			}
			after = &c
		}
		out, err := h.svc.Album(r.Context(), chi.URLParam(r, "id"), after, limit, web.UserID(r))
		web.Reply(w, r, out, err)
	})
	r.Get("/{id}/photo-months", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.Months(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
		web.Reply(w, r, out, err)
	})
	r.Delete("/{id}/photos", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			PhotoIDs []string `json:"photoIds"`
		}
		if !web.Decode(w, r, &in) {
			return
		}
		ids, err := bulkIDs(in.PhotoIDs)
		if err != nil {
			web.Reply(w, r, nil, err)
			return
		}
		web.Done(w, r, h.svc.DeleteMany(r.Context(), chi.URLParam(r, "id"), ids, web.UserID(r)))
	})
}
