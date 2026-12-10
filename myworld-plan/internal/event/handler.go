package event

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves /api/v1/plan/events. Comments and to-dos under /{eventId} are mounted by
// their own packages on the router Routes returns.
type Handler struct {
	svc       *Service
	calendars *calendar.Service
}

func NewHandler(svc *Service, calendars *calendar.Service) *Handler {
	return &Handler{svc: svc, calendars: calendars}
}

// Routes mounts the event routes and calls sub for the routes under /{eventId}.
func (h *Handler) Routes(r chi.Router, sub ...func(chi.Router)) {
	r.Route("/api/v1/plan/events", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", h.inRange)
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in CreateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Create(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Get("/recurrence-rules", h.rules)
		r.Post("/recurrence-rules", func(w http.ResponseWriter, r *http.Request) {
			var in RuleRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.CreateRule(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/recurrence-rules/{ruleId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.DeleteRule(r.Context(), chi.URLParam(r, "ruleId"), web.UserID(r)))
		})
		r.Delete("/series/{groupId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.DeleteSeries(r.Context(), chi.URLParam(r, "groupId"), web.UserID(r)))
		})
		r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Get(r.Context(), chi.URLParam(r, "id"), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in UpdateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Update(r.Context(), chi.URLParam(r, "id"), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Delete(r.Context(), chi.URLParam(r, "id"), web.UserID(r)))
		})
		for _, mount := range sub {
			mount(r)
		}
	})
}

func (h *Handler) inRange(w http.ResponseWriter, r *http.Request) {
	from, ok1 := web.QueryDateTime(r, "from")
	to, ok2 := web.QueryDateTime(r, "to")
	if !ok1 || !ok2 {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	out, err := h.svc.InRange(r.Context(), web.QueryString(r, "calendarId"), web.UserID(r), from, to)
	web.Reply(w, r, out, err)
}

func (h *Handler) rules(w http.ResponseWriter, r *http.Request) {
	userID := web.UserID(r)
	mine, err := h.calendars.Mine(r.Context(), userID)
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	names := map[string]string{}
	for _, c := range mine {
		names[c.ID] = c.CalendarName
	}
	out, err := h.svc.Rules(r.Context(), userID, names)
	web.Reply(w, r, out, err)
}
