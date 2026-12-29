package extract

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves /api/v1/plan/extractions.
type Handler struct {
	svc     *Service
	uploads *dayphoto.Uploads
}

// NewHandler takes the Uploads the photo routes share, so a photo sent here counts against the
// same limits on uploads handled at once.
func NewHandler(svc *Service, uploads *dayphoto.Uploads) *Handler {
	return &Handler{svc: svc, uploads: uploads}
}

/* The text parts of an upload. textBytes is MaxText characters of four bytes, the longest UTF-8 writes one. */
const (
	fieldKind = "kind"
	fieldText = "text"
	textBytes = MaxText * 4
	/* uploadWait is how long an upload waits for its turn, so one sent several times at once gets the same extraction each time. */
	uploadWait = 30 * time.Second
)

// Routes mounts the routes. Everyone signed in may ask /access; the rest answers COMMON404 to
// whoever does not have the feature, the answer of a route that does not exist.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/plan/extractions", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/access", func(w http.ResponseWriter, r *http.Request) {
			web.Reply(w, r, h.svc.Access(web.UserID(r)), nil)
		})
		r.Group(func(r chi.Router) {
			r.Use(h.enabled)
			r.Post("/", h.create)
			r.Get("/", func(w http.ResponseWriter, r *http.Request) {
				out, err := h.svc.List(r.Context(), web.UserID(r))
				web.Reply(w, r, out, err)
			})
			r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
				out, err := h.svc.Get(r.Context(), web.PathID(r, "id"), web.UserID(r))
				web.Reply(w, r, out, err)
			})
			r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
				web.Done(w, r, h.svc.Discard(r.Context(), web.PathID(r, "id"), web.UserID(r)))
			})
			r.Post("/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
				out, err := h.svc.Retry(r.Context(), web.PathID(r, "id"), web.UserID(r))
				if err != nil {
					response.Fail(w, r, err)
					return
				}
				accepted(w, out)
			})
			r.Patch("/{id}/items/{itemId}", func(w http.ResponseWriter, r *http.Request) {
				if p, ok := readPatch(w, r, false); ok {
					out, err := h.svc.PatchItem(r.Context(), web.PathID(r, "id"), web.PathID(r, "itemId"), web.UserID(r), p)
					web.Reply(w, r, out, err)
				}
			})
			r.Post("/{id}/items/{itemId}/save", func(w http.ResponseWriter, r *http.Request) {
				if p, ok := readPatch(w, r, true); ok {
					out, err := h.svc.SaveItem(r.Context(), web.PathID(r, "id"), web.PathID(r, "itemId"), web.UserID(r), p)
					web.Reply(w, r, out, err)
				}
			})
			r.Delete("/{id}/items/{itemId}", func(w http.ResponseWriter, r *http.Request) {
				web.Done(w, r, h.svc.DiscardItem(r.Context(), web.PathID(r, "id"), web.PathID(r, "itemId"), web.UserID(r)))
			})
		})
	})
}

func (h *Handler) enabled(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.svc.Access(web.UserID(r)).Enabled {
			response.Fail(w, r, response.ErrNotFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

/* accepted writes 202 with the success envelope: the extraction is stored and being worked on. */
func accepted(w http.ResponseWriter, out any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": out})
}

/* create reads the multipart upload: kind, then file (photo, voice memo) or text, and an optional uploadKey. */
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	isNew := false
	form := dayphoto.Form{Fields: []string{fieldKind, fieldText, dayphoto.UploadKeyField}, FieldBytes: textBytes, NoFile: true, Wait: uploadWait}
	out, err := h.uploads.Receive(w, r, form, func(data []byte, values map[string]string) (any, error) {
		key, err := dayphoto.UploadKey(values)
		if err != nil {
			return nil, err
		}
		kind := strings.ToLower(strings.TrimSpace(values[fieldKind]))
		res, created, err := h.svc.Create(r.Context(), web.UserID(r), kind, data, values[fieldText], key)
		isNew = created
		return res, err
	})
	switch {
	case err != nil:
		response.Fail(w, r, err)
	case isNew:
		accepted(w, out)
	default:
		response.OK(w, out)
	}
}

/*
readPatch reads the fields a person sends for a candidate. Only keys that are present count: null
clears a memo, a color or the calendar, and is refused for the others. optional lets the body be
missing altogether (saving a candidate as it is).
*/
func readPatch(w http.ResponseWriter, r *http.Request, optional bool) (Patch, bool) {
	var p Patch
	if optional {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		if err != nil {
			response.Fail(w, r, response.ErrInvalidRequest)
			return p, false
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			return p, true
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
	}
	var body map[string]json.RawMessage
	if !web.Decode(w, r, &body) {
		return p, false
	}
	ok := true
	text := func(key string) *string {
		raw, sent := body[key]
		if !sent {
			return nil
		}
		var v *string
		if json.Unmarshal(raw, &v) != nil || v == nil {
			ok = false
		}
		return v
	}
	clearable := func(key string) **string {
		raw, sent := body[key]
		if !sent {
			return nil
		}
		var v *string
		if json.Unmarshal(raw, &v) != nil {
			ok = false
		}
		return &v
	}
	when := func(key string) *jtimeValue {
		raw, sent := body[key]
		if !sent {
			return nil
		}
		var v jtimeValue
		if json.Unmarshal(raw, &v.t) != nil || v.t.Value() == nil {
			ok = false
			return nil
		}
		return &v
	}
	p.Title, p.AllDayYn = text(FieldTitle), text(FieldAllDay)
	p.Memo, p.Color, p.CalendarID = clearable(FieldMemo), clearable(FieldColor), clearable(FieldCalendar)
	if v := when(FieldStart); v != nil {
		p.StartDt = v.t.Value()
	}
	if v := when(FieldEnd); v != nil {
		p.EndDt = v.t.Value()
	}
	if p.CalendarID != nil && *p.CalendarID != nil {
		id := web.ID(**p.CalendarID)
		*p.CalendarID = &id
	}
	if !ok {
		response.Fail(w, r, response.ErrInvalidRequest)
	}
	return p, ok
}

/* jtimeValue holds one date-time read from a body. */
type jtimeValue struct{ t jtime.DateTime }
