package broker

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// Handler serves /api/v1/invest/broker-keys (BrokerKeyController). Every route needs a user.
type Handler struct {
	svc *KeyService
}

func NewHandler(svc *KeyService) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/broker-keys", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", h.mine)
		r.Post("/", h.register)
		r.Get("/supported-brokers", h.supported)
		r.Get("/{id}/accounts", h.accounts)
		r.Put("/{id}", h.update)
		r.Patch("/{id}/nickname", h.rename)
		r.Delete("/{id}", h.delete)
	})
}

func userID(r *http.Request) string { return authheader.From(r.Context()).ID }

func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Mine(r.Context(), userID(r))
	httpx.Reply(w, r, out, err)
}

func readKeyInput(w http.ResponseWriter, r *http.Request) (KeyInput, error) {
	b, err := httpx.Body(w, r)
	if err != nil {
		return KeyInput{}, err
	}
	var in KeyInput
	for _, f := range []struct {
		name string
		dst  **string
	}{{"brokerCode", &in.BrokerCode}, {"appKey", &in.AppKey}, {"appSecret", &in.AppSecret}, {"accountNo", &in.AccountNo},
		{"nickname", &in.Nickname}} {
		if *f.dst, err = b.Str(f.name); err != nil {
			return KeyInput{}, httpx.ErrUnreadable
		}
	}
	return in, nil
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	in, err := readKeyInput(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.svc.Register(r.Context(), userID(r), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	in, err := readKeyInput(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	out, err := h.svc.Update(r.Context(), userID(r), chi.URLParam(r, "id"), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	b, err := httpx.Body(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	nickname, err := b.Str("nickname")
	if err != nil {
		httpx.Reply(w, r, nil, httpx.ErrUnreadable)
		return
	}
	out, err := h.svc.Rename(r.Context(), userID(r), chi.URLParam(r, "id"), nickname)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, nil, h.svc.Delete(r.Context(), userID(r), chi.URLParam(r, "id")))
}

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Accounts(r.Context(), userID(r), chi.URLParam(r, "id"))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) supported(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, h.svc.Supported(), nil)
}
