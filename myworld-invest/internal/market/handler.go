package market

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// Handler serves /api/v1/invest/market.
type Handler struct {
	indicators *Indicators
}

func NewHandler(indicators *Indicators) *Handler { return &Handler{indicators: indicators} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/market", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/indicators", h.list)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, h.indicators.Get(r.Context(), authheader.From(r.Context()).ID), nil)
}
