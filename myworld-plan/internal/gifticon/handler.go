package gifticon

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/dayphoto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves /api/v1/plan/calendars/{id}/gifticons.
type Handler struct {
	svc     *Service
	uploads *dayphoto.Uploads
}

func NewHandler(svc *Service, uploads *dayphoto.Uploads) *Handler {
	return &Handler{svc: svc, uploads: uploads}
}

// Mount adds the routes to the calendars router (already behind authheader.RequireUser).
func (h *Handler) Mount(r chi.Router) {
	r.Route("/{id}/gifticons", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			q, err := ParseListQuery(web.QueryString(r, "used"), web.QueryString(r, "cursor"), web.QueryString(r, "limit"))
			if err != nil {
				web.Reply(w, r, nil, err)
				return
			}
			out, err := h.svc.List(r.Context(), web.PathID(r, "id"), q, web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			h.uploads.Serve(w, r, []string{"title", "expireDate", dayphoto.UploadKeyField}, func(data []byte, form map[string]string) (any, error) {
				d, err := formDetails(form)
				if err != nil {
					return nil, err
				}
				key, err := dayphoto.UploadKey(form)
				if err != nil {
					return nil, err
				}
				return h.svc.Upload(r.Context(), web.PathID(r, "id"), d, data, key, web.UserID(r))
			})
		})
		r.Put("/{gid}", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				Title      *string     `json:"title"`
				ExpireDate *jtime.Date `json:"expireDate"`
			}
			if !web.Decode(w, r, &in) {
				return
			}
			d, err := NewDetails(in.Title, in.ExpireDate.Value())
			if err != nil {
				web.Reply(w, r, nil, err)
				return
			}
			out, err := h.svc.Update(r.Context(), web.PathID(r, "id"), web.PathID(r, "gid"), d, web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Delete("/{gid}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Delete(r.Context(), web.PathID(r, "id"), web.PathID(r, "gid"), web.UserID(r)))
		})
		r.Put("/{gid}/used", h.setUsed(true))
		r.Delete("/{gid}/used", h.setUsed(false))
		r.Get("/{gid}/"+dayphoto.KindOriginal, h.image(dayphoto.KindOriginal))
		r.Get("/{gid}/"+dayphoto.KindThumbnail, h.image(dayphoto.KindThumbnail))
	})
}

/* formDetails reads the text parts of an upload; a blank expireDate is none, a malformed one COMMON400. */
func formDetails(form map[string]string) (Details, error) {
	title := form["title"]
	var expire *time.Time
	if v := form["expireDate"]; v != "" {
		date, err := jtime.ParseDate(v)
		if err != nil {
			return Details{}, response.ErrInvalidRequest
		}
		expire = &date
	}
	return NewDetails(&title, expire)
}

func (h *Handler) setUsed(used bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.SetUsed(r.Context(), web.PathID(r, "id"), web.PathID(r, "gid"), used, web.UserID(r))
		web.Reply(w, r, out, err)
	}
}

/* image writes the bytes. No cache keeps them: a gifticon shown after its member left could still be spent. */
func (h *Handler) image(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := h.svc.Image(r.Context(), web.PathID(r, "id"), web.PathID(r, "gid"), kind, web.UserID(r))
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
		_, _ = w.Write(f.Data)
	}
}
