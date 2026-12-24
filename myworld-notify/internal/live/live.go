// Package live is the realtime connection: one server-sent event stream per open screen or
// desktop app, fed by whatever a feature stored. Features (the inbox now, chat later) publish a
// Signal after they stored something and turn a Signal back into the events to show.
//
// A Signal crosses pods on a Redis Pub/Sub channel and carries ids only. The pod that holds a
// connection of that user reads the content from the database, so a title or a body never
// travels on the channel, and nothing is sent that was not stored first.
package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// KindKick ends every connection of the user, on every pod. Other kinds belong to the Feed.
const KindKick = "kick"

// EventReset tells the screen that events may have been missed and it must read the lists again.
const EventReset = "reset"

// HeaderLastEventID is the id of the last event the screen got before it reconnected.
const HeaderLastEventID = "Last-Event-ID"

// Signal says that something of one user changed. ID is the id of the stored thing, when there is one.
type Signal struct {
	Kind   string `json:"k"`
	UserID string `json:"u"`
	ID     string `json:"i,omitempty"`
}

// Event is one server-sent event. ID is set only on events a reconnect can continue from.
type Event struct {
	Name string
	ID   string
	Data any
}

// Feed is the feature side of the stream.
type Feed interface {
	/* Opening is what a new connection gets first: what was stored after lastID (empty: nothing to continue from), then the state now. */
	Opening(ctx context.Context, userID, lastID string) ([]Event, error)
	/* Events turns a Signal into the events for that user's connections. */
	Events(ctx context.Context, s Signal) ([]Event, error)
}

// Transport carries payloads between pods.
type Transport interface {
	Publish(ctx context.Context, payload string) error
	/* Listen calls on for every payload until ctx ends, and lost when payloads may have been missed. */
	Listen(ctx context.Context, on func(payload string), lost func())
}

// Options are the limits of a connection. Zero values are replaced by the defaults.
type Options struct {
	/* Heartbeat is how often a comment line is written so a proxy does not cut a quiet connection. */
	Heartbeat time.Duration
	/* MaxAge ends a connection so the screen comes back with a fresh token. */
	MaxAge time.Duration
	/* MaxPerUser is how many connections one user may hold on this pod. */
	MaxPerUser int
	/* Buffer is how many frames may wait for one connection before it is ended as too slow. */
	Buffer int
	/* WriteTimeout bounds one write to a connection. */
	WriteTimeout time.Duration
	/* LoadTimeout bounds the database reads for one Signal or one new connection. */
	LoadTimeout time.Duration
}

// Defaults of Options.
const (
	DefaultHeartbeat  = 25 * time.Second
	DefaultMaxAge     = 15 * time.Minute
	DefaultMaxPerUser = 5
	defaultBuffer     = 64
	defaultWrite      = 10 * time.Second
	defaultLoad       = 5 * time.Second
)

func (o Options) withDefaults() Options {
	if o.Heartbeat <= 0 {
		o.Heartbeat = DefaultHeartbeat
	}
	if o.MaxAge <= 0 {
		o.MaxAge = DefaultMaxAge
	}
	if o.MaxPerUser <= 0 {
		o.MaxPerUser = DefaultMaxPerUser
	}
	if o.Buffer <= 0 {
		o.Buffer = defaultBuffer
	}
	if o.WriteTimeout <= 0 {
		o.WriteTimeout = defaultWrite
	}
	if o.LoadTimeout <= 0 {
		o.LoadTimeout = defaultLoad
	}
	return o
}

// Live holds this pod's connections and the way to the other pods.
type Live struct {
	hub  *hub
	bus  Transport
	opts Options
}

func New(bus Transport, opts Options) *Live {
	opts = opts.withDefaults()
	return &Live{hub: newHub(opts.MaxPerUser, opts.Buffer), bus: bus, opts: opts}
}

// Publish tells every pod about a change. Call it only after the change is stored.
func (l *Live) Publish(ctx context.Context, s Signal) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return l.bus.Publish(ctx, string(b))
}

// Run hands the signals of all pods to this pod's connections until ctx ends, then ends every
// connection so the HTTP server can stop.
func (l *Live) Run(ctx context.Context, feed Feed) {
	slog.Info("[live.Live] 실시간 연결 전달 시작", "heartbeat", l.opts.Heartbeat.String(), "maxAge", l.opts.MaxAge.String(),
		"maxPerUser", l.opts.MaxPerUser)
	l.bus.Listen(ctx, func(payload string) { l.deliver(ctx, feed, payload) }, l.lost)
	l.hub.close()
	slog.Info("[live.Live] 실시간 연결 정리 완료")
}

func (l *Live) deliver(ctx context.Context, feed Feed, payload string) {
	var s Signal
	if err := json.Unmarshal([]byte(payload), &s); err != nil || s.UserID == "" {
		slog.Warn("[live.Live] 읽을 수 없는 신호를 버림")
		return
	}
	if s.Kind == KindKick {
		l.hub.kick(s.UserID)
		return
	}
	if !l.hub.has(s.UserID) {
		return
	}
	loadCtx, cancel := context.WithTimeout(ctx, l.opts.LoadTimeout)
	defer cancel()
	events, err := feed.Events(loadCtx, s)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("[live.Live] 신호의 내용을 읽지 못해 다시 읽기를 알림", "kind", s.Kind, "userId", s.UserID, "id", s.ID, "error", err.Error())
			l.hub.send(s.UserID, resetFrame)
		}
		return
	}
	if frame := encode(events); len(frame) > 0 {
		l.hub.send(s.UserID, frame)
	}
}

/* lost runs when the channel was reconnected: signals published meanwhile are gone, so every screen reads again. */
func (l *Live) lost() {
	slog.Warn("[live.Live] 전달 채널이 다시 연결됨, 모든 연결에 다시 읽기를 알림", "connections", l.hub.count())
	l.hub.broadcast(resetFrame)
}

var (
	resetFrame = encode([]Event{{Name: EventReset, Data: struct{}{}}})
	pingFrame  = []byte(": ping\n\n")
)

/* encode writes the events as one frame, so they reach a connection together or not at all. */
func encode(events []Event) []byte {
	var b bytes.Buffer
	for _, e := range events {
		data, err := json.Marshal(e.Data)
		if err != nil {
			slog.Error("[live.Live] 이벤트를 만들지 못함", "event", e.Name, "error", err.Error())
			continue
		}
		b.WriteString("event: " + e.Name + "\n")
		if e.ID != "" {
			b.WriteString("id: " + e.ID + "\n")
		}
		b.WriteString("data: ")
		b.Write(data)
		b.WriteString("\n\n")
	}
	return b.Bytes()
}

// Handler serves the stream. The user is the one in X-User-Id; mount it behind authheader.RequireUser.
func (l *Live) Handler(feed Feed) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		userID := authheader.From(ctx).ID
		/* Joined before the opening is read, so nothing stored in between is missed. It may arrive twice instead. */
		c, err := l.hub.join(userID)
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		defer l.hub.leave(c)
		loadCtx, cancel := context.WithTimeout(ctx, l.opts.LoadTimeout)
		opening, err := feed.Opening(loadCtx, userID, r.Header.Get(HeaderLastEventID))
		cancel()
		if err != nil {
			response.Fail(w, r, err)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		started := time.Now()
		slog.InfoContext(ctx, "[live.Live] 실시간 연결 시작", "userId", userID)
		reason := l.pump(ctx, w, c, encode(opening))
		slog.InfoContext(ctx, "[live.Live] 실시간 연결 종료", "userId", userID, "reason", reason, "seconds", int(time.Since(started).Seconds()))
	}
}

/* pump writes frames until the connection ends, and returns why it ended. */
func (l *Live) pump(ctx context.Context, w http.ResponseWriter, c *conn, opening []byte) string {
	rc := http.NewResponseController(w)
	/* The deadline is the connection's, not the request's: clear it for whatever the connection does next. */
	defer func() { _ = rc.SetWriteDeadline(time.Time{}) }()
	write := func(frame []byte) bool {
		if err := rc.SetWriteDeadline(time.Now().Add(l.opts.WriteTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if _, err := w.Write(frame); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	/* An empty opening still flushes, so the screen sees the response start. */
	if !write(opening) {
		return "write-failed"
	}
	beat := time.NewTicker(l.opts.Heartbeat)
	defer beat.Stop()
	end := time.NewTimer(l.opts.MaxAge)
	defer end.Stop()
	for {
		frame := pingFrame
		select {
		case <-ctx.Done():
			return "client-gone"
		case <-c.done:
			return c.reason
		case <-end.C:
			return "max-age"
		case <-beat.C:
		case frame = <-c.out:
		}
		if !write(frame) {
			return "write-failed"
		}
	}
}
