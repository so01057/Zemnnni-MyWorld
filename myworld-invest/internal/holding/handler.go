package holding

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// Handler serves /api/v1/invest/manual-holdings. Every route needs a user and works on that
// user's rows only.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/manual-holdings", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Put("/{id}", h.update)
		r.Patch("/{id}", h.patch)
		r.Delete("/{id}", h.delete)
	})
}

func userID(r *http.Request) string { return authheader.From(r.Context()).ID }

// input reads the body. A field of the wrong JSON type (an object for a name) is unreadable;
// a wrong value is left to the service, which answers field by field.
func input(w http.ResponseWriter, r *http.Request) (Input, error) {
	b, err := httpx.Body(w, r)
	if err != nil {
		return Input{}, err
	}
	return fieldsOf(b)
}

func fieldsOf(b jv.Body) (Input, error) {
	var in Input
	var err error
	for _, f := range []struct {
		name string
		dst  **string
	}{{"accountLabel", &in.AccountLabel}, {"stockCode", &in.StockCode}, {"memo", &in.Memo}} {
		if *f.dst, err = b.Str(f.name); err != nil {
			return in, httpx.ErrUnreadable
		}
	}
	if in.Quantity, err = b.Decimal("quantity"); err != nil {
		return in, httpx.ErrUnreadable
	}
	if in.AvgPrice, err = b.Decimal("avgPrice"); err != nil {
		return in, httpx.ErrUnreadable
	}
	if in.DividendPerShare, err = b.Decimal("dividendPerShare"); err != nil {
		return in, httpx.ErrUnreadable
	}
	return in, nil
}

// patchInput reads the body of a PATCH. A field that is there, null too, is sent; one that is not
// there stays as it is stored.
func patchInput(w http.ResponseWriter, r *http.Request) (PatchInput, error) {
	var in PatchInput
	b, err := httpx.Body(w, r)
	if err != nil {
		return in, err
	}
	if in.Input, err = fieldsOf(b); err != nil {
		return in, err
	}
	if in.ExpectedStockCode, err = b.Str("expectedStockCode"); err != nil {
		return in, httpx.ErrUnreadable
	}
	if in.DividendOnlyIfEmpty, err = b.Bool("dividendOnlyIfEmpty"); err != nil {
		return in, httpx.ErrUnreadable
	}
	for name, sent := range map[string]*bool{"accountLabel": &in.Sent.AccountLabel, "stockCode": &in.Sent.StockCode,
		"quantity": &in.Sent.Quantity, "avgPrice": &in.Sent.AvgPrice, "memo": &in.Sent.Memo, "dividendPerShare": &in.Sent.DividendPerShare} {
		_, *sent = b[name]
	}
	return in, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.List(r.Context(), userID(r))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, err := input(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.svc.Create(r.Context(), userID(r), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	in, err := input(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.svc.Update(r.Context(), userID(r), httpx.PathVar(r, "id"), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	in, err := patchInput(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.svc.Patch(r.Context(), userID(r), httpx.PathVar(r, "id"), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, nil, h.svc.Delete(r.Context(), userID(r), httpx.PathVar(r, "id")))
}
