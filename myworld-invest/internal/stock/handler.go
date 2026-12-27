package stock

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// Handler serves /api/v1/invest/stocks (StockChartController).
type Handler struct {
	sync   *Syncer
	chart  *ChartService
	detail *DetailService
	// bg is where the manual sync runs; it outlives the request.
	bg context.Context
}

func NewHandler(bg context.Context, sync *Syncer, chart *ChartService, detail *DetailService) *Handler {
	return &Handler{bg: bg, sync: sync, chart: chart, detail: detail}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/stocks", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/search", h.search)
		r.With(authheader.RequireAdmin).Post("/sync", h.syncAll)
		r.Get("/{stockCode}/detail", h.getDetail)
		r.Get("/{stockCode}/price", h.quote)
		r.Get("/{stockCode}/chart", h.getChart)
	})
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q, err := httpx.Param(r, "q")
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.sync.Search(r.Context(), q)
	httpx.Reply(w, r, out, err)
}

// syncAll starts a full sync in the background and answers right away. No screen calls it: an
// admin does, when the master must not wait for the weekly sync.
func (h *Handler) syncAll(w http.ResponseWriter, r *http.Request) {
	slog.InfoContext(r.Context(), "[StockChartController] 수동 동기화 요청", "userId", authheader.From(r.Context()).ID)
	go h.sync.SyncAll(h.bg)
	httpx.Reply(w, r, "동기화를 시작했습니다. 수 분 후 검색에 반영됩니다.", nil)
}

func (h *Handler) getDetail(w http.ResponseWriter, r *http.Request) {
	out, err := h.detail.DetailOf(r.Context(), authheader.From(r.Context()).ID, httpx.PathVar(r, "stockCode"))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) quote(w http.ResponseWriter, r *http.Request) {
	out, err := h.detail.QuoteOf(r.Context(), authheader.From(r.Context()).ID, httpx.PathVar(r, "stockCode"))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) getChart(w http.ResponseWriter, r *http.Request) {
	out, err := h.chart.Get(r.Context(), authheader.From(r.Context()).ID, httpx.PathVar(r, "stockCode"), httpx.StrParam(r, "period", "1M"))
	httpx.Reply(w, r, out, err)
}
