package sponsors

import (
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Handler is the HTTP layer of the sponsors.
type Handler struct {
	svc     *Service
	members reviews.Members
}

func NewHandler(svc *Service, members reviews.Members) *Handler {
	return &Handler{svc: svc, members: members}
}

/* Body limits: JSON edits, and one banner with room for the multipart framing. */
const (
	maxJSON   = 16 << 10
	maxUpload = MaxBannerBytes + 64<<10
)

/*
Routes mounts the API under the feature path (…/review). The list and the banners need a signed-in
member, checked here as well as by the policy row; everything under /admin needs the ADMIN role,
checked here as well as by the guard's /admin rule.
*/
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(reviews.RequireMember(h.members))
		r.Get("/sponsors", h.choices)
		r.Get("/sponsors/{id}/banner", h.banner)
	})
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/admin/sponsors", h.list)
		r.Post("/admin/sponsors", h.create)
		r.Patch("/admin/sponsors/{id}", h.update)
		r.Put("/admin/sponsors/{id}/banner", h.uploadBanner)
		r.Delete("/admin/sponsors/{id}/banner", h.deleteBanner)
	})
}

func actor(r *http.Request) string { return authheader.From(r.Context()).ID }

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSON)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}

func (h *Handler) choices(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Choices(r.Context()))
}

/*
banner streams the sponsor's banner under its export name (00_협찬배너.png). It may be cached
privately for a short while: the address stays the same when an admin replaces the banner.
*/
func (h *Handler) banner(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.OpenBanner(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	defer b.Body.Close()
	w.Header().Set("Content-Type", b.ContentType)
	if b.Size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(b.Size, 10))
	}
	w.Header().Set("Content-Disposition", reviews.ContentDisposition("attachment", b.FileName))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, b.Body); err != nil {
		slog.WarnContext(r.Context(), "[Handler] 협찬처 배너 내려주다 끊김", "sponsorId", chi.URLParam(r, "id"), "err", err)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.List(r.Context()))
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	out, err := h.svc.Create(r.Context(), in, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, actor(r)))
}

/* uploadBanner takes the first file part of a multipart body; other fields are skipped. */
func (h *Handler) uploadBanner(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "multipart/form-data" {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	var file io.Reader
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			response.Fail(w, r, response.ErrInvalidRequest)
			return
		}
		if p.FileName() != "" {
			file = p
			break
		}
		_ = p.Close()
	}
	reply(w, r)(h.svc.UploadBanner(r.Context(), chi.URLParam(r, "id"), file, actor(r)))
}

func (h *Handler) deleteBanner(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.DeleteBanner(r.Context(), chi.URLParam(r, "id"), actor(r)))
}
