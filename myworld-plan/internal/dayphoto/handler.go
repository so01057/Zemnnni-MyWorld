package dayphoto

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves the day photo routes under /api/v1/plan/calendars/{id}.
type Handler struct {
	svc     *Service
	uploads *Uploads
}

func NewHandler(svc *Service, uploads *Uploads) *Handler { return &Handler{svc: svc, uploads: uploads} }

// Mount adds the routes to the calendars router (already behind authheader.RequireUser).
func (h *Handler) Mount(r chi.Router) {
	r.Route("/{id}/days/{date}", func(r chi.Router) {
		r.Get("/photos", h.withDate(func(w http.ResponseWriter, r *http.Request, date time.Time) {
			out, err := h.svc.List(r.Context(), web.PathID(r, "id"), date, web.UserID(r))
			web.Reply(w, r, out, err)
		}))
		r.Post("/photos", h.withDate(func(w http.ResponseWriter, r *http.Request, date time.Time) {
			h.uploads.Serve(w, r, []string{UploadKeyField}, func(data []byte, form map[string]string) (any, error) {
				key, err := UploadKey(form)
				if err != nil {
					return nil, err
				}
				return h.svc.Upload(r.Context(), web.PathID(r, "id"), date, data, key, web.UserID(r))
			})
		}))
		r.Put("/cover", h.withDate(func(w http.ResponseWriter, r *http.Request, date time.Time) {
			var in struct {
				PhotoID string `json:"photoId"`
			}
			if web.Decode(w, r, &in) {
				out, err := h.svc.SetCover(r.Context(), web.PathID(r, "id"), date, web.ID(in.PhotoID), web.UserID(r))
				web.Reply(w, r, out, err)
			}
		}))
		r.Get("/photo-logs", h.withDate(func(w http.ResponseWriter, r *http.Request, date time.Time) {
			out, err := h.svc.Logs(r.Context(), web.PathID(r, "id"), date, web.UserID(r))
			web.Reply(w, r, out, err)
		}))
	})
	h.mountAlbum(r)
	r.Get("/{id}/photo-covers", func(w http.ResponseWriter, r *http.Request) {
		from, fromOK := web.QueryDate(r, "from")
		to, toOK := web.QueryDate(r, "to")
		out, err := h.svc.Covers(r.Context(), web.PathID(r, "id"), datePtr(from, fromOK), datePtr(to, toOK), web.UserID(r))
		web.Reply(w, r, out, err)
	})
	r.Put("/{id}/photos/{photoId}", func(w http.ResponseWriter, r *http.Request) {
		h.uploads.Serve(w, r, nil, func(data []byte, _ map[string]string) (any, error) {
			return h.svc.Replace(r.Context(), web.PathID(r, "id"), web.PathID(r, "photoId"), data, web.UserID(r))
		})
	})
	r.Delete("/{id}/photos/{photoId}", func(w http.ResponseWriter, r *http.Request) {
		web.Done(w, r, h.svc.Delete(r.Context(), web.PathID(r, "id"), web.PathID(r, "photoId"), web.UserID(r)))
	})
	r.Get("/{id}/photos/{photoId}/"+KindOriginal, h.image(KindOriginal))
	r.Get("/{id}/photos/{photoId}/"+KindThumbnail, h.image(KindThumbnail))
}

/* withDate reads the {date} path value; a malformed one is COMMON400. */
func (h *Handler) withDate(next func(http.ResponseWriter, *http.Request, time.Time)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		date, err := jtime.ParseDate(chi.URLParam(r, "date"))
		if err != nil {
			response.Fail(w, r, response.ErrInvalidRequest)
			return
		}
		next(w, r, date)
	}
}

/*
 * image writes the bytes. A URL with the current ?v= never changes content (a replace makes a
 * new version), so the browser may keep it for a year; it stays private to this user's cache.
 * Without the current version the browser revalidates with the ETag.
 */
func (h *Handler) image(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, err := h.svc.Image(r.Context(), web.PathID(r, "id"), web.PathID(r, "photoId"), kind, web.UserID(r))
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		etag := `"` + web.PathID(r, "photoId") + "-" + strconv.Itoa(f.Version) + "-" + kind + `"`
		w.Header().Set("ETag", etag)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Query().Get("v") == strconv.Itoa(f.Version) {
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "private, no-cache")
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", f.ContentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
		_, _ = w.Write(f.Data)
	}
}

/* maxFieldBytes bounds one text part of an upload. */
const maxFieldBytes = 4 << 10

// Form says what an upload may carry next to its file: the text parts named in Fields, each at
// most FieldBytes long (0: maxFieldBytes), whether it may come without a file, and how long it waits
// for a slot when all are taken (0: not at all).
type Form struct {
	Fields     []string
	FieldBytes int
	NoFile     bool
	Wait       time.Duration
}

// readForm reads a multipart upload: the part named "file", at most one byte past MaxBytes so the
// size rule in Check can tell "too large" apart, and the text parts the form names. A body that
// is not multipart, or has no file part when the form needs one, is PLAN046; a body far past the limit is cut off as
// PLAN047; a text part that is too long or cannot be stored is COMMON400.
func readForm(w http.ResponseWriter, r *http.Request, form Form) ([]byte, map[string]string, error) {
	fieldBytes := form.FieldBytes
	if fieldBytes <= 0 {
		fieldBytes = maxFieldBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, nil, planerr.New(planerr.DayPhotoFileRequired)
	}
	var data []byte
	values := map[string]string{}
	for data == nil || len(form.Fields) > 0 {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, uploadError(err)
		}
		name := part.FormName()
		switch {
		case name == "file" && data == nil:
			if data, err = io.ReadAll(io.LimitReader(part, MaxBytes+1)); err != nil {
				return nil, nil, uploadError(err)
			}
			if data == nil {
				data = []byte{}
			}
		case slices.Contains(form.Fields, name):
			text, err := io.ReadAll(io.LimitReader(part, int64(fieldBytes)+1))
			if err != nil {
				return nil, nil, uploadError(err)
			}
			if len(text) > fieldBytes || !web.Storable(string(text)) {
				return nil, nil, response.ErrInvalidRequest
			}
			values[name] = string(text)
		}
	}
	if data == nil && !form.NoFile {
		return nil, nil, planerr.New(planerr.DayPhotoFileRequired)
	}
	/* net/http notices that the client is gone, and ends the request's context, only once the body is
	   read to its end. What follows the parts is not needed, so an error in it does not matter. */
	_, _ = io.Copy(io.Discard, r.Body)
	return data, values, nil
}

func uploadError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return planerr.New(planerr.DayPhotoTooLarge, MaxMegabytes)
	}
	return planerr.New(planerr.DayPhotoFileRequired)
}

func datePtr(t time.Time, ok bool) *time.Time {
	if !ok {
		return nil
	}
	return &t
}
