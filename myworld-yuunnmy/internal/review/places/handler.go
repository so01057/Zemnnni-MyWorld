package places

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-yuunnmy/internal/review/reviews"
)

// Handler is the review form's searches: GET …/review/places?query= by store name and GET
// …/review/places/address?query= by address.
type Handler struct {
	svc     *Service
	members reviews.Members
}

func NewHandler(svc *Service, members reviews.Members) *Handler {
	return &Handler{svc: svc, members: members}
}

// Routes mounts the searches under the feature path (…/review). Like the reviews, they need a
// signed-in yuunnmy member whatever the access policy rows say.
func (h *Handler) Routes(r chi.Router) {
	member := r.With(reviews.RequireMember(h.members))
	member.Get("/places", h.search)
	member.Get("/places/address", h.searchAddress)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Search(r.Context(), authheader.From(r.Context()).ID, r.URL.Query().Get("query"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) searchAddress(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SearchAddress(r.Context(), authheader.From(r.Context()).ID, r.URL.Query().Get("query"))
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}
