package access

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Handler is the HTTP layer of the access feature.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

const maxJSON = 16 << 10

// Routes mounts the API under the feature path (…/access). The guard's policy rows say the same
// (AUTHENTICATED, and ADMIN under /admin); these checks hold even if the rows are changed.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Post("/requests", h.apply)
		r.Get("/requests/me", h.mine)
	})
	r.Route("/admin", func(r chi.Router) {
		r.Use(authheader.RequireAdmin)
		r.Get("/requests", h.list)
		r.Post("/requests/{id}/approve", h.approve)
		r.Post("/requests/{id}/reject", h.reject)
		r.Get("/members", h.members)
		r.Post("/members/{userId}/revoke", h.revoke)
	})
}

/*
JoinGate guards the go-common join route (POST joinPath): only a user whose request is APPROVED
gets through, everyone else, admins too, gets 403 ACCESS003. The path is compared decoded and
cleaned, without case, so a spelling the router would not route anyway is refused too rather than
slipping past. Withdraw and status pass untouched.
*/
func (h *Handler) JoinGate(joinPath string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := authheader.From(r.Context())
			if !strings.EqualFold(r.Method, http.MethodPost) || !samePath(r.URL, joinPath) || !u.SignedIn() {
				next.ServeHTTP(w, r)
				return
			}
			ok, err := h.svc.Approved(r.Context(), u.ID)
			if err != nil {
				response.Fail(w, r, err)
				return
			}
			if !ok {
				response.Fail(w, r, ErrNotApproved)
				return
			}
			next.ServeHTTP(w, r)
			h.svc.Settle(r.Context(), u.ID)
		})
	}
}

func samePath(u *url.URL, want string) bool {
	p := u.EscapedPath()
	if d, err := url.PathUnescape(p); err == nil {
		p = d
	}
	return strings.EqualFold(path.Clean("/"+p), want)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSON)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, r *http.Request) func(any, error) {
	return func(out any, err error) {
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		response.OK(w, out)
	}
}

type applyInput struct {
	Note string `json:"note"`
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request) {
	var in applyInput
	if !readJSON(w, r, &in) {
		return
	}
	reply(w, r)(h.svc.Apply(r.Context(), authheader.From(r.Context()).ID, in.Note))
}

func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Mine(r.Context(), authheader.From(r.Context()).ID))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.List(r.Context(), r.URL.Query().Get("status")))
}

func (h *Handler) approve(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Approve(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context()).ID))
}

func (h *Handler) reject(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Reject(r.Context(), chi.URLParam(r, "id"), authheader.From(r.Context()).ID))
}

func (h *Handler) members(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Members(r.Context()))
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	reply(w, r)(h.svc.Revoke(r.Context(), chi.URLParam(r, "userId"), authheader.From(r.Context()).ID))
}
