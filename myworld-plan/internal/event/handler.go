package event

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/calendar"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/platform"
	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/web"
)

// Handler serves /api/v1/plan/events. Comments under /{eventId} are mounted by
// their own package on the router Routes returns.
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
				in.CalendarID = cleanID(in.CalendarID)
				out, err := h.svc.Create(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Get("/recurrence-rules", h.rules)
		r.Post("/recurrence-rules", func(w http.ResponseWriter, r *http.Request) {
			var in RuleRequest
			if web.Decode(w, r, &in) {
				in.CalendarID = cleanID(in.CalendarID)
				out, err := h.svc.CreateRule(r.Context(), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/recurrence-rules/{ruleId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.DeleteRule(r.Context(), web.PathID(r, "ruleId"), web.UserID(r)))
		})
		r.Delete("/series/{groupId}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.DeleteSeries(r.Context(), web.PathID(r, "groupId"), web.UserID(r)))
		})
		r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			out, err := h.svc.Get(r.Context(), PathID(r), web.UserID(r))
			web.Reply(w, r, out, err)
		})
		r.Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in UpdateRequest
			if web.Decode(w, r, &in) {
				out, err := h.svc.Update(r.Context(), PathID(r), in, web.UserID(r))
				web.Reply(w, r, out, err)
			}
		})
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			web.Done(w, r, h.svc.Delete(r.Context(), PathID(r), web.UserID(r)))
		})
		for _, mount := range sub {
			mount(r)
		}
	})
}

// PathID reads the {id} path value of an event, stored or virtual ("{ruleId}~{date}"), through
// web.ID. A virtual ID with a malformed rule part keeps its date, so the rule is what is missing.
func PathID(r *http.Request) string { return eventID(chi.URLParam(r, "id")) }

func eventID(s string) string {
	if !IsVirtual(s) {
		return web.ID(s)
	}
	ruleID, date, ok := ParseVirtualID(s)
	if !ok {
		return ""
	}
	return VirtualID(web.ID(ruleID), date)
}

func cleanID(s *string) *string { return platform.Ptr(web.ID(platform.Deref(s))) }

func (h *Handler) inRange(w http.ResponseWriter, r *http.Request) {
	from, ok1 := web.QueryDateTime(r, "from")
	to, ok2 := web.QueryDateTime(r, "to")
	if !ok1 || !ok2 {
		response.Fail(w, r, response.ErrInvalidRequest)
		return
	}
	var calendarID *string
	if v := web.QueryString(r, "calendarId"); v != nil && *v != "" {
		calendarID = cleanID(v)
	}
	out, err := h.svc.InRange(r.Context(), calendarID, web.UserID(r), from, to)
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
