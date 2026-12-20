package desktop

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Handler is the HTTP layer of the desktop releases.
type Handler struct {
	svc     *Service
	members reviews.Members
}

func NewHandler(svc *Service, members reviews.Members) *Handler {
	return &Handler{svc: svc, members: members}
}

const maxBody = 16 << 10

/*
Routes mounts the API under the feature path (…/review). The latest release and its file need a
signed-in member, checked here as well as by the policy row; everything under /admin needs the
ADMIN role, checked here as well as by the guard's /admin rule.
*/
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(reviews.RequireMember(h.members))
		r.Get("/desktop-releases/latest", h.latest)
		r.Get("/desktop-releases/latest/file", h.file)
	})
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/admin/desktop-releases", h.list)
		r.Post("/admin/desktop-releases", h.register)
		r.Post("/admin/desktop-releases/{id}/activate", h.activate)
		r.Post("/admin/desktop-releases/{id}/deactivate", h.deactivate)
		r.Delete("/admin/desktop-releases/{id}", h.remove)
	})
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

func (h *Handler) latest(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Latest(r.Context()))
}

/*
file streams the active zip from the bucket without holding it in memory. It is never cached:
the address stays the same from one release to the next.
*/
func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	rel, rc, err := h.svc.OpenLatest(r.Context())
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Length", strconv.FormatInt(rel.ByteSize, 10))
	w.Header().Set("Content-Disposition", reviews.ContentDisposition("attachment", rel.FileName))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	n, err := io.CopyN(w, rc, rel.ByteSize)
	if err != nil {
		slog.WarnContext(r.Context(), "[desktop] 데스크톱 앱 내려받기 끊김", "version", rel.Version, "byteSize", rel.ByteSize, "sent", n)
		return
	}
	slog.InfoContext(r.Context(), "[desktop] 데스크톱 앱 내려받기", "version", rel.Version, "byteSize", rel.ByteSize, "result", "OK")
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.List(r.Context()))
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in Input
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	out, err := h.svc.Register(r.Context(), in, authheader.From(r.Context()).ID)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Activate(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context()).ID))
}

func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Deactivate(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context()).ID))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}
