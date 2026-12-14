package calendar

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves /api/v1/plan/calendars.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Routes mounts the calendar routes and calls sub for routes under /{id} that other packages
// own (day photos).
func (h *Handler) Routes(r chi.Router, sub ...func(chi.Router)) {
	r.Route("/api/v1/plan/calendars", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in CreateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Create(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Mine(r.Context(), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Post("/join", func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				InviteCode *string `json:"inviteCode"`
			}
			if web.Decode(w, r, &in) {
				out, err := h.svc.Join(r.Context(), in.InviteCode, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Get(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in CreateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Delete(r.Context(), chi.URLParam(r, "id"), web.UserID(r)))
		})
		r.Delete("/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.RemoveMember(r.Context(), chi.URLParam(r, "id"), chi.URLParam(r, "userId"), web.UserID(r)))
		})
		r.Put("/{id}/nickname", func(w http.ResponseWriter, r *http.Request) {
			var in NicknameRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.UpdateNickname(r.Context(), chi.URLParam(r, "id"), in.Nickname, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Post("/{id}/invite-code/regenerate", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.RegenerateInviteCode(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		for _, mount := range sub {
			mount(r)
		}
	})
}
