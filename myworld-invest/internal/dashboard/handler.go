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
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/quote"
)

// Handler serves /api/v1/invest/dashboard (DashboardController).
type Handler struct {
	svc *Service
	// quotes pushes realtime trade prices into open streams. Nil or disabled: rounds only.
	quotes *quote.Hub
	// done ends open streams when the service shuts down (http.Server.Shutdown waits for them).
	done <-chan struct{}
	// allFailedLog keeps a user whose accounts all fail from writing a line every round.
	allFailedLog logGate
}

func NewHandler(svc *Service, quotes *quote.Hub, done <-chan struct{}) *Handler {
	return &Handler{svc: svc, quotes: quotes, done: done}
}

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
// interval, until the client goes away. A round that fails sends "event:error" (see StreamError)
// and the stream stays open, so the next round can recover.
// Between rounds it pushes "event:quote" (quote.Quote) whenever a stock the user holds trades,
// while the user's realtime quote connection is up; each round tells the hub what is held now.
// The gateway authenticates this path by the Authorization header only, so the web app reads it
// with fetch (EventSource cannot send headers). A token in the query string is not accepted.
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
	sub := h.quotes.Open(userID)
	defer sub.Close()
	h.svc.Renew(userID)
	round := time.NewTimer(0)
	defer round.Stop()
	held := time.NewTimer(time.Hour)
	defer held.Stop()
	for {
		ok := true
		select {
		case <-ctx.Done():
			return
		case <-h.done:
			return
		case <-round.C:
			ok = h.push(ctx, w, flusher, userID)
			round.Reset(every)
		case <-sub.Ready():
			ok = pushQuotes(w, flusher, sub, held)
		case <-held.C:
			ok = pushQuotes(w, flusher, sub, held)
		}
		if !ok {
			slog.Info("[DashboardController] SSE 클라이언트 연결 종료", "userId", userID)
			return
		}
	}
}

// pushQuotes sends the quotes that are due and sets held for the ones sent too recently.
func pushQuotes(w http.ResponseWriter, flusher http.Flusher, sub *quote.Subscription, held *time.Timer) bool {
	quotes, wait := sub.Take()
	if wait > 0 {
		held.Reset(wait)
	}
	if len(quotes) == 0 {
		return true
	}
	var out []byte
	for _, q := range quotes {
		out = append(out, Event("quote", q)...)
	}
	return write(w, flusher, out)
}

// StreamError is the data of an "event:error". Code is DASHBOARD_FAILED (the dashboard could not
// be built) or ALL_BROKERS_FAILED (the user has keys but no account made it in); Message is the
// text the screen shows as is.
type StreamError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Stream error codes.
const (
	ErrDashboardFailed  = "DASHBOARD_FAILED"
	ErrAllBrokersFailed = "ALL_BROKERS_FAILED"
)

var (
	dashboardFailed  = StreamError{Code: ErrDashboardFailed, Message: "대시보드를 불러오지 못했습니다. 잠시 후 다시 시도됩니다."}
	allBrokersFailed = StreamError{Code: ErrAllBrokersFailed, Message: "등록된 증권사 계좌를 하나도 불러오지 못했습니다."}
)

// push sends one round. It reports false when the connection is gone.
func (h *Handler) push(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, userID string) bool {
	return write(w, flusher, h.round(ctx, userID))
}

// round builds the events of one round: the dashboard, then an error when no account made it
// in, or only an error when the dashboard could not be built. Nil means the client is gone.
// The "all accounts failed" line is logged once a minute per user while it lasts, with the
// count of the rounds held back as "repeated".
func (h *Handler) round(ctx context.Context, userID string) []byte {
	data, target, err := h.svc.Shared(ctx, userID, h.quotes.Broker())
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		slog.WarnContext(ctx, "[DashboardController] SSE 데이터 생성 실패", "userId", userID, "err", err)
		return Event("error", dashboardFailed)
	}
	h.quotes.Sync(userID, target)
	data.Realtime = h.quotes.Live(userID)
	out := Event("dashboard", data)
	if data.AllFailed() {
		if log, repeated := h.allFailedLog.fail(userID, ErrAllBrokersFailed); log {
			attrs := []any{"userId", userID, "failed", len(data.FailedBrokers)}
			if repeated > 0 {
				attrs = append(attrs, "repeated", repeated)
			}
			slog.WarnContext(ctx, "[DashboardController] SSE 모든 계좌 실패", attrs...)
		}
		out = append(out, Event("error", allBrokersFailed)...)
	} else {
		h.allFailedLog.ok(userID)
	}
	return out
}

func write(w http.ResponseWriter, flusher http.Flusher, events []byte) bool {
	if events == nil {
		return false
	}
	if _, err := w.Write(events); err != nil {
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
