package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// Handler serves /api/v1/invest/dashboard (DashboardController).
type Handler struct {
	svc *Service
	// done ends open streams when the service shuts down (http.Server.Shutdown waits for them).
	done <-chan struct{}
}

func NewHandler(svc *Service, done <-chan struct{}) *Handler { return &Handler{svc: svc, done: done} }

func (h *Handler) Routes(r chi.Router) {
	r.Route("/api/v1/invest/dashboard", func(r chi.Router) {
		r.Use(authheader.RequireUser)
		r.Get("/", h.get)
		r.Get("/stream", h.stream)
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	userID := authheader.From(r.Context()).ID
	slog.InfoContext(r.Context(), "[DashboardController] 대시보드 조회", "userId", userID)
	out, err := h.svc.Build(r.Context(), userID)
	httpx.Reply(w, r, out, err)
}

// Interval bounds the SSE push period in seconds (default 5, clamped to 5..300).
func Interval(n int) time.Duration {
	return time.Duration(max(5, min(300, n))) * time.Second
}

// stream pushes "event:dashboard" with the dashboard JSON right away and then after each
// interval, until the client goes away. A dashboard that fails to build skips that round.
// EventSource cannot send headers, so the gateway authenticates ?access_token= for this path.
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	n, err := httpx.IntParam(r, "interval", 5)
	if err != nil {
		httpx.Reply(w, r, nil, err)
		return
	}
	userID := authheader.From(r.Context()).ID
	every := Interval(n)
	slog.InfoContext(r.Context(), "[DashboardController] SSE 스트림 연결", "userId", userID, "interval", every.String())

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	ctx := r.Context()
	defer slog.Info("[DashboardController] SSE 스트림 정리 완료", "userId", userID)
	for {
		if !h.push(ctx, w, flusher, userID) {
			slog.Info("[DashboardController] SSE 클라이언트 연결 종료", "userId", userID)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-h.done:
			return
		case <-time.After(every):
		}
	}
}

// push sends one event. It reports false when the connection is gone.
func (h *Handler) push(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, userID string) bool {
	data, err := h.svc.Build(ctx, userID)
	if err != nil {
		if ctx.Err() != nil {
			return false
		}
		slog.WarnContext(ctx, "[DashboardController] SSE 데이터 생성 실패", "userId", userID, "err", err)
		return true
	}
	if _, err := w.Write(Event("dashboard", data)); err != nil {
		return false
	}
	if flusher != nil {
		flusher.Flush()
	}
	return true
}

// Event formats one SSE event the way Spring's SseEmitter did: "event:<name>\ndata:<json>\n\n".
func Event(name string, data any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		slog.Error("[DashboardController] SSE 직렬화 실패", "err", err)
	}
	body := bytes.TrimRight(buf.Bytes(), "\n")
	out := make([]byte, 0, len(body)+len(name)+16)
	out = append(out, "event:"+name+"\ndata:"...)
	out = append(out, body...)
	return append(out, "\n\n"...)
}
