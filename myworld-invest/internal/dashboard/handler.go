package dashboard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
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
	// beat, writeLimit and life are StreamBeat, StreamWriteLimit and StreamLife; tests shorten them.
	beat, writeLimit, life time.Duration
}

// How a stream is kept from outliving its screen.
const (
	// StreamBeat is how often a comment line goes out on a stream. The screen ignores it; it is
	// there so that a write is tried, and a client that went away noticed, between rounds too.
	StreamBeat = 15 * time.Second
	// StreamWriteLimit is how long one write to a stream may take. A write that fails or is not
	// done by then ends the stream.
	StreamWriteLimit = 15 * time.Second
	// StreamLife is how long one stream lasts. The screen then connects again, as it does after
	// any other end of the stream.
	StreamLife = 30 * time.Minute
)

func NewHandler(svc *Service, quotes *quote.Hub, done <-chan struct{}) *Handler {
	return &Handler{svc: svc, quotes: quotes, done: done, beat: StreamBeat, writeLimit: StreamWriteLimit, life: StreamLife}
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
	out, err := h.svc.Screen(r.Context(), userID)
	httpx.Reply(w, r, out, err)
}

// Interval bounds the SSE push period in seconds (default 5, clamped to 5..300).
func Interval(n int) time.Duration {
	return time.Duration(max(5, min(300, n))) * time.Second
}

// builtRound is the events of one round. failed: the user saw an error, so the next round comes
// after the asked interval also while the markets are closed.
type builtRound struct {
	events []byte
	failed bool
}

// stream pushes a comment line at once, "event:dashboard" with the dashboard JSON as soon as it is
// there and then after each interval (while both markets are closed after a minute at the soonest,
// see Service.pace), until the client goes away or the stream is StreamLife old. A round that fails sends
// "event:error" (see StreamError) and the stream stays open, so the next round can recover.
// Every StreamBeat a comment line goes out, also while a round waits for its collection. Any write that fails or takes longer than
// StreamWriteLimit ends the stream, which gives its place in the quote hub back.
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
	out := &eventWriter{w: w, rc: http.NewResponseController(w), limit: h.writeLimit}
	/* the headers and a comment line go out now: the first round may wait seconds for the brokers */
	if !out.send(heartbeat) {
		return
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
	beat := time.NewTicker(h.beat)
	defer beat.Stop()
	life := time.NewTimer(h.life)
	defer life.Stop()
	/* a round is built beside the loop, one at a time, so a round that waits for its
	   collection holds back neither the comment lines nor the quotes */
	rctx, stop := context.WithCancel(ctx)
	built := make(chan builtRound, 1)
	var building sync.WaitGroup
	defer func() {
		stop()
		building.Wait()
	}()
	for {
		ok := true
		select {
		case <-ctx.Done():
			return
		case <-h.done:
			return
		case <-life.C:
			slog.Info("[DashboardController] SSE 스트림 수명 만료", "userId", userID)
			return
		case <-round.C:
			building.Go(func() { built <- h.round(rctx, userID) })
		case b := <-built:
			ok = out.send(b.events)
			next := every
			if !b.failed {
				next = h.svc.pace(every)
			}
			round.Reset(next)
		case <-sub.Ready():
			ok = pushQuotes(out, sub, held)
		case <-held.C:
			ok = pushQuotes(out, sub, held)
		case <-beat.C:
			ok = out.send(heartbeat)
		}
		if !ok {
			slog.Info("[DashboardController] SSE 클라이언트 연결 종료", "userId", userID)
			return
		}
	}
}

// pushQuotes sends the quotes that are due and sets held for the ones sent too recently.
func pushQuotes(out *eventWriter, sub *quote.Subscription, held *time.Timer) bool {
	quotes, wait := sub.Take()
	if wait > 0 {
		held.Reset(wait)
	}
	if len(quotes) == 0 {
		return true
	}
	var events []byte
	for _, q := range quotes {
		events = append(events, Event("quote", q)...)
	}
	return out.send(events)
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

// round builds the events of one round: the dashboard, then an error when no account made it
// in, or only an error when the dashboard could not be built. Nil means the client is gone.
// The "all accounts failed" line is logged once a minute per user while it lasts, with the
// count of the rounds held back as "repeated".
func (h *Handler) round(ctx context.Context, userID string) builtRound {
	data, target, err := h.svc.Shared(ctx, userID, h.quotes.Broker())
	if err != nil {
		if ctx.Err() != nil {
			return builtRound{}
		}
		slog.WarnContext(ctx, "[DashboardController] SSE 데이터 생성 실패", "userId", userID, "error", logsafe.Error(err))
		return builtRound{events: Event("error", dashboardFailed), failed: true}
	}
	h.quotes.Sync(userID, target)
	data.Realtime = h.quotes.Live(userID)
	out := Event("dashboard", data)
	failed := data.AllFailed()
	if failed {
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
	return builtRound{events: out, failed: failed}
}

// heartbeat is an SSE comment line: a client reads it and makes no event of it.
var heartbeat = []byte(":\n\n")

// eventWriter writes the events of one stream.
type eventWriter struct {
	w     http.ResponseWriter
	rc    *http.ResponseController
	limit time.Duration
}

// send writes events and flushes them. It reports false when the stream is over: there was
// nothing to send (nil, see round), or the write failed or was not done within limit.
func (e *eventWriter) send(events []byte) bool {
	if events == nil {
		return false
	}
	/* a writer that takes no deadline or cannot flush (a test recorder) is written as it is */
	if err := e.rc.SetWriteDeadline(time.Now().Add(e.limit)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return false
	}
	if _, err := e.w.Write(events); err != nil {
		return false
	}
	err := e.rc.Flush()
	return err == nil || errors.Is(err, http.ErrNotSupported)
}

// Event formats one SSE event the way Spring's SseEmitter did: "event:<name>\ndata:<json>\n\n".
func Event(name string, data any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(data); err != nil {
		slog.Error("[DashboardController] SSE 직렬화 실패", "error", logsafe.Error(err))
	}
	body := bytes.TrimRight(buf.Bytes(), "\n")
	out := make([]byte, 0, len(body)+len(name)+16)
	out = append(out, "event:"+name+"\ndata:"...)
	out = append(out, body...)
	return append(out, "\n\n"...)
}
