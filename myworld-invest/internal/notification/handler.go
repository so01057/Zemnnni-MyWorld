package notification

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// Handler serves /api/v1/invest/notification (NotificationController). Every route needs a
// user except the Kakao OAuth callback, which the browser reaches without a token: the router
// mounts it outside the access policies with CallbackPath and KakaoCallback, and the one-time
// state from auth-url names the user instead.
type Handler struct {
	settings    *SettingService
	connect     *ConnectService
	scheduler   *Scheduler
	frontendURL string
}

func NewHandler(settings *SettingService, connect *ConnectService, scheduler *Scheduler, frontendURL string) *Handler {
	return &Handler{settings: settings, connect: connect, scheduler: scheduler, frontendURL: frontendURL}
}

// CallbackPath is where Kakao sends the browser back after consent.
const CallbackPath = "/api/v1/invest/notification/kakao/callback"

// Routes adds every notification route but the callback; all of them need a user.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/notification", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(authheader.RequireUser)
			r.Get("/settings", h.list)
			r.Post("/settings", h.create)
			r.Put("/settings/{id}", h.update)
			r.Delete("/settings/{id}", h.delete)
			r.Get("/settings/{id}/watchlist", h.watchList)
			r.Post("/settings/{id}/watchlist", h.addWatch)
			r.Delete("/settings/{id}/watchlist/{stockId}", h.deleteWatch)
			r.Post("/settings/{id}/test", h.sendTest)
			r.Get("/kakao/auth-url", h.authURL)
			r.Post("/kakao/disconnect", h.disconnect)
		})
	})
}

func userID(r *http.Request) string { return authheader.From(r.Context()).ID }

func readSetting(b jv.Body) (SettingInput, error) {
	var in SettingInput
	var err error
	if in.Label, err = b.Str("label"); err != nil {
		return in, httpx.ErrUnreadable
	}
	if in.NotifyTime, err = b.Str("notifyTime"); err != nil {
		return in, httpx.ErrUnreadable
	}
	if in.EmailAddress, err = b.Str("emailAddress"); err != nil {
		return in, httpx.ErrUnreadable
	}
	for _, f := range []struct {
		name string
		dst  *bool
	}{{"active", &in.Active}, {"emailEnabled", &in.EmailEnabled}, {"kakaoEnabled", &in.KakaoEnabled}} {
		if *f.dst, err = b.Bool(f.name); err != nil {
			return in, httpx.ErrUnreadable
		}
	}
	return in, nil
}

func (h *Handler) settingBody(w http.ResponseWriter, r *http.Request) (SettingInput, bool) {
	b, err := httpx.Body(w, r)
	if err == nil {
		var in SettingInput
		if in, err = readSetting(b); err == nil {
			return in, true
		}
	}
	httpx.Reply(w, r, nil, err)
	return SettingInput{}, false
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out, err := h.settings.Settings(r.Context(), userID(r))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, ok := h.settingBody(w, r)
	if !ok {
		return
	}
	out, err := h.settings.Create(r.Context(), userID(r), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	in, ok := h.settingBody(w, r)
	if !ok {
		return
	}
	out, err := h.settings.Update(r.Context(), userID(r), httpx.PathVar(r, "id"), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, nil, h.settings.Delete(r.Context(), userID(r), httpx.PathVar(r, "id")))
}

// watchList does not check that the setting is the caller's, as in Java.
func (h *Handler) watchList(w http.ResponseWriter, r *http.Request) {
	out, err := h.settings.WatchList(r.Context(), httpx.PathVar(r, "id"))
	httpx.Reply(w, r, out, err)
}

func (h *Handler) addWatch(w http.ResponseWriter, r *http.Request) {
	b, err := httpx.Body(w, r)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	var in WatchInput
	for _, f := range []struct {
		name string
		dst  **string
	}{{"stockCode", &in.StockCode}, {"stockName", &in.StockName}, {"country", &in.Country}} {
		if *f.dst, err = b.Str(f.name); err != nil {
			httpx.Reply(w, r, nil, httpx.ErrUnreadable)
			return
		}
	}
	if in.Include, err = b.Bool("include"); err != nil {
		httpx.Reply(w, r, nil, httpx.ErrUnreadable)
		return
	}
	out, err := h.settings.AddOrUpdateWatch(r.Context(), userID(r), httpx.PathVar(r, "id"), in)
	httpx.Reply(w, r, out, err)
}

func (h *Handler) deleteWatch(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, nil, h.settings.DeleteWatch(r.Context(), userID(r), httpx.PathVar(r, "id"), httpx.PathVar(r, "stockId")))
}

// TestResult is the answer of a test send.
type TestResult struct {
	Result  string `json:"result"`
	Message string `json:"message"`
}

func (h *Handler) sendTest(w http.ResponseWriter, r *http.Request) {
	id := httpx.PathVar(r, "id")
	if err := h.scheduler.DispatchNow(r.Context(), userID(r), id); err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	slog.InfoContext(r.Context(), "[NotificationController] 테스트 발송 완료", "userId", userID(r), "settingId", id)
	httpx.Reply(w, r, TestResult{Result: "ok", Message: "설정된 채널로 테스트 발송했습니다."}, nil)
}

// AuthURLResponse is KakaoAuthUrlResponse.
type AuthURLResponse struct {
	URL string `json:"url"`
}

func (h *Handler) authURL(w http.ResponseWriter, r *http.Request) {
	url, err := h.connect.AuthURL(r.Context(), userID(r))
	httpx.Reply(w, r, AuthURLResponse{URL: url}, err)
}

func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request) {
	httpx.Reply(w, r, nil, h.connect.Disconnect(r.Context(), userID(r)))
}

// KakaoCallback finishes the OAuth flow and sends the browser back to the web app with
// ?kakao=connected|no_consent|error. Failures become "error" instead of an error page. It
// trusts no user header: the user comes from the state ConnectService.Connect takes.
func (h *Handler) KakaoCallback(w http.ResponseWriter, r *http.Request) {
	code, err := httpx.Param(r, "code")
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	var state *string
	if q := r.URL.Query(); q.Has("state") {
		s := q.Get("state")
		state = &s
	}
	result, err := h.connect.Connect(r.Context(), code, state)
	if err != nil {
		slog.ErrorContext(r.Context(), "[NotificationController] 카카오 콜백 처리 실패", "error", logsafe.Error(err))
		result = Failed
	}
	w.Header().Set("Location", h.frontendURL+"?kakao="+string(result))
	w.WriteHeader(http.StatusFound)
}
