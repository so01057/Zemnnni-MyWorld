package report

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer for reports.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes mounts /reports under the blog base path. It needs a signed-in user and no role: a
// request with a personal API key carries none, and ADMIN opens nobody else's reports.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/reports", func(r chi.Router) {
		r.Use(noStore, authheader.RequireUser)
		r.NotFound(func(w http.ResponseWriter, r *http.Request) { response.Fail(w, r, response.ErrNotFound) })
		r.Post("/", h.save)
		r.Get("/", h.list)
		r.Get("/{kind}/{key}", h.get)
		r.Delete("/{kind}/{key}", h.remove)
	})
}

// noStore keeps every answer, errors too, out of browser and proxy caches.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		next.ServeHTTP(w, r)
	})
}

func userID(r *http.Request) string { return authheader.From(r.Context()).ID }

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	in, err := readInput(w, r)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	out, created, err := h.svc.Save(r.Context(), userID(r), in)
	switch {
	case err != nil:
		response.Fail(w, r, err)
	case created:
		response.Created(w, out)
	default:
		response.OK(w, out)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.List(r.Context(), userID(r), q.Get("kind"), q.Get("service"), q.Get("before"), q.Get("limit"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Get(r.Context(), userID(r), chi.URLParam(r, "kind"), chi.URLParam(r, "key"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), userID(r), chi.URLParam(r, "kind"), chi.URLParam(r, "key")); err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, nil)
}

// maxRequest leaves room for a full body in JSON, where one byte can take six (\u0009).
const maxRequest = 6*maxBody + 16<<10

// readInput reads the body strictly: a field it does not know is refused, not ignored. Broken
// UTF-8 is refused here because the JSON decoder would quietly replace it.
func readInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	var in Input
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	if err != nil {
		return in, response.ErrInvalidRequest
	}
	var fields map[string]json.RawMessage
	if !utf8.Valid(raw) || json.Unmarshal(raw, &fields) != nil {
		return in, response.ErrInvalidRequest
	}
	known := map[string]any{"kind": &in.Kind, "key": &in.Key, "service": &in.Service, "reportDate": &in.ReportDate,
		"title": &in.Title, "summary": &in.Summary, "body": &in.Body, "notify": &in.Notify}
	bad := map[string]string{}
	for name, value := range fields {
		to, ok := known[name]
		switch {
		case !ok:
			bad[name] = "모르는 칸이다"
		case bytes.Equal(value, []byte("null")):
			/* The same as leaving it out. */
		case json.Unmarshal(value, to) != nil:
			bad[name] = "값의 꼴이 올바르지 않다"
		}
	}
	if len(bad) > 0 {
		return in, invalid(bad)
	}
	return in, nil
}
