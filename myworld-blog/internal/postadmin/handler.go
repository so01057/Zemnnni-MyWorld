package postadmin

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer of the admin post API. Every route needs the ADMIN role, which
// the gateway puts in X-User-Role after checking the token.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// maxBody bounds a request: a post body is markdown text, images are not uploaded.
const maxBody = 1 << 20

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/admin/posts", h.listPosts)
		r.Post("/admin/posts", h.createPost)
		r.Get("/admin/posts/{postId}", h.getPost)
		r.Put("/admin/posts/{postId}", h.updatePost)
		r.Put("/admin/posts/{postId}/status", h.setStatus)
		r.Get("/admin/post-statuses", h.statuses)
		r.Get("/admin/categories", h.categories)
		r.Post("/admin/categories", h.createCategory)
		r.Put("/admin/categories/{code}", h.updateCategory)
		r.Get("/admin/series", h.series)
		r.Post("/admin/series", h.createSeries)
		r.Put("/admin/series/{code}", h.updateSeries)
	})
}

func (h *Handler) listPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	reply(w, r)(h.svc.ListPosts(r.Context(), q.Get("status"), page, size))
}

func (h *Handler) getPost(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.GetPost(r.Context(), chi.URLParam(r, "postId")))
}

func (h *Handler) createPost(w http.ResponseWriter, r *http.Request) {
	var in PostInput
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.CreatePost(r.Context(), in, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updatePost(w http.ResponseWriter, r *http.Request) {
	var in PostInput
	if decode(w, r, &in) {
		reply(w, r)(h.svc.UpdatePost(r.Context(), chi.URLParam(r, "postId"), in, actor(r)))
	}
}

func (h *Handler) setStatus(w http.ResponseWriter, r *http.Request) {
	var in StatusInput
	if decode(w, r, &in) {
		reply(w, r)(h.svc.SetStatus(r.Context(), chi.URLParam(r, "postId"), in, actor(r)))
	}
}

func (h *Handler) statuses(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Statuses(r.Context()))
}

func (h *Handler) categories(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Categories(r.Context()))
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryItem
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.SaveCategory(r.Context(), in.Code, in, true, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	var in CategoryItem
	if decode(w, r, &in) {
		reply(w, r)(h.svc.SaveCategory(r.Context(), chi.URLParam(r, "code"), in, false, actor(r)))
	}
}

func (h *Handler) series(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Series(r.Context()))
}

func (h *Handler) createSeries(w http.ResponseWriter, r *http.Request) {
	var in SeriesItem
	if !decode(w, r, &in) {
		return
	}
	out, err := h.svc.SaveSeries(r.Context(), in.Code, in, true, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) updateSeries(w http.ResponseWriter, r *http.Request) {
	var in SeriesItem
	if decode(w, r, &in) {
		reply(w, r)(h.svc.SaveSeries(r.Context(), chi.URLParam(r, "code"), in, false, actor(r)))
	}
}

func actor(r *http.Request) string { return authheader.From(r.Context()).ID }

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

// reply writes a service result: 200 with the data, or the error as a ProblemDetail.
func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}
