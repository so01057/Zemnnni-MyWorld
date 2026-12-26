package dividend

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// Handler serves /api/v1/invest/dividends. Every route needs a user and reads that user's rows
// only.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/dividends", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", h.list)
		r.Get("/summary", h.summary)
	})
}

// summary reads year (this year in KST when it is missing).
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	year := 0
	if v := strings.TrimSpace(r.URL.Query().Get("year")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			httpx.Reply(w, r, nil, ErrQuery)
			return
		}
		year = n
	}
	out, err := h.svc.Summary(r.Context(), authheader.From(r.Context()).ID, year)
	httpx.Reply(w, r, out, err)
}

// list reads stockCode and cursor, both optional.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.List(r.Context(), authheader.From(r.Context()).ID, strings.TrimSpace(q.Get("stockCode")), q.Get("cursor"))
	httpx.Reply(w, r, out, err)
}
