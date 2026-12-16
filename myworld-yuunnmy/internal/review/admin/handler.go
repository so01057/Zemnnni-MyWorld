package admin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer. Every route needs the ADMIN role, which the gateway puts in
// X-User-Role after checking the token (go-common authheader, the same check as the blog admin).
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

const maxBody = 64 << 10

// Routes mounts the admin API under the feature path (…/review).
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Post("/admin/collect", h.collect)
		r.Get("/admin/collect-runs", h.runs)
		r.Get("/admin/posts", h.posts)
		r.Get("/admin/posts/{logNo}", h.post)
		r.Patch("/admin/posts/{logNo}", h.setSource)
		r.Get("/admin/stats", h.stats)
	})
}

/* CollectInput is the optional POST body. limit may also come as a query parameter. */
type CollectInput struct {
	Limit int `json:"limit"`
}

func (h *Handler) collect(w http.ResponseWriter, r *http.Request) {
	var in CollectInput
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			response.Fail(w, r, response.ErrInvalidRequest)
			return
		}
		in.Limit = n
	}
	out, err := h.svc.StartCollect(r.Context(), in.Limit, actor(r))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.Created(w, out)
}

func (h *Handler) runs(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Runs(r.Context()))
}

func (h *Handler) posts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	reply(w, r)(h.svc.Posts(r.Context(), page, size))
}

func (h *Handler) post(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Post(r.Context(), chi.URLParam(r, "logNo")))
}

func (h *Handler) setSource(w http.ResponseWriter, r *http.Request) {
	var in SourceInput
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	reply(w, r)(h.svc.SetSource(r.Context(), chi.URLParam(r, "logNo"), in, actor(r)))
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reply(w, r)(h.svc.Stats(r.Context(), StatsQuery{From: q.Get("from"), To: q.Get("to"), Source: q.Get("source")}))
}

func actor(r *http.Request) string { return authheader.From(r.Context()).ID }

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
