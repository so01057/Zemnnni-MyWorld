package post

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer: it reads the request, calls the service, writes the response.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Routes mounts every public read endpoint. All of them work without login.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/posts", h.list)
	r.Get("/posts/{slug}", h.get)
	r.Get("/categories", h.categories)
	r.Get("/tags", h.tags)
	r.Get("/series", h.series)
	r.Get("/llms.txt", h.llms)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("size"))
	f := Filter{Category: q.Get("category"), Tag: strings.ToLower(q.Get("tag")), Series: q.Get("series")}
	result, err := h.svc.List(r.Context(), f, page, size)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, result)
}

// get serves both /posts/{slug} (JSON for the viewer) and /posts/{slug}.md (plain markdown).
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if plain, ok := strings.CutSuffix(slug, ".md"); ok {
		md, err := h.svc.Markdown(r.Context(), plain)
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="`+plain+`.md"`)
		_, _ = w.Write([]byte(md))
		return
	}
	d, err := h.svc.Get(r.Context(), slug)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, d)
}

func (h *Handler) categories(w http.ResponseWriter, r *http.Request) {
	writeGroups(w, r, h.svc.Categories)
}

func (h *Handler) tags(w http.ResponseWriter, r *http.Request) { writeGroups(w, r, h.svc.Tags) }

func (h *Handler) series(w http.ResponseWriter, r *http.Request) { writeGroups(w, r, h.svc.Series) }

func writeGroups(w http.ResponseWriter, r *http.Request, load func(context.Context) ([]Group, error)) {
	groups, err := load(r.Context())
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, groups)
}

func (h *Handler) llms(w http.ResponseWriter, r *http.Request) {
	txt, err := h.svc.LLMsTxt(r.Context())
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(txt))
}
