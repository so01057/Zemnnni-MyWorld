package comment

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer for comments.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes mounts the comment endpoints under the blog base path. Writing works without
// login; /admin needs the ADMIN role the gateway put in X-User-Role.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/posts/{slug}/comments", h.list)
	r.Post("/posts/{slug}/comments", h.create)
	r.Put("/comments/{id}", h.update)
	r.Delete("/comments/{id}", h.remove)
	r.With(authheader.RequireAdmin).Patch("/admin/comments/{id}", h.moderate)
}

const maxBodyBytes = 16 << 10

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return response.ErrInvalidRequest
	}
	return nil
}

// ClientIP is the address Traefik saw. Traefik overwrites X-Real-Ip on every request, so a
// client cannot choose it; without Traefik (local stack) the gateway's address is used.
func ClientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-Ip")); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context(), chi.URLParam(r, "slug"), authheader.From(r.Context()))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in NewInput
	if err := decode(w, r, &in); err != nil {
		response.Fail(w, r, err)
		return
	}
	out, err := h.svc.Create(r.Context(), chi.URLParam(r, "slug"), in, authheader.From(r.Context()), ClientIP(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

type changeInput struct {
	Body     string `json:"body"`
	Password string `json:"password"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in changeInput
	if err := decode(w, r, &in); err != nil {
		response.Fail(w, r, err)
		return
	}
	if err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), in.Body, in.Password, authheader.From(r.Context())); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}

// remove takes the password in the body: DELETE with a body is allowed, and a password
// never belongs in a URL.
func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	var in changeInput
	if r.ContentLength != 0 {
		if err := decode(w, r, &in); err != nil {
			response.Fail(w, r, err)
			return
		}
	}
	if err := h.svc.Delete(r.Context(), chi.URLParam(r, "id"), in.Password, authheader.From(r.Context())); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}

type moderateInput struct {
	Action string `json:"action"`
}

func (h *Handler) moderate(w http.ResponseWriter, r *http.Request) {
	var in moderateInput
	if err := decode(w, r, &in); err != nil {
		response.Fail(w, r, err)
		return
	}
	if err := h.svc.Moderate(r.Context(), chi.URLParam(r, "id"), strings.ToUpper(in.Action), authheader.From(r.Context())); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}
