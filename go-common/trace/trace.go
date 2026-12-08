// Package trace carries the X-Trace-Id header through a request, like the Java
// TraceIdFilter: accept the gateway's ID if it looks safe, otherwise make one, echo it in
// the response, and put it on every log line.
package trace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
)

// Header is the trace header name shared with the gateway and Java services.
const Header = "X-Trace-Id"

var valid = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

type key struct{}

// Generate returns a new 32-character hex ID (the Java side uses a UUID without hyphens).
func Generate() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AcceptOrGenerate keeps an incoming ID only when it is short and alphanumeric, which
// stops log injection through the header.
func AcceptOrGenerate(incoming string) string {
	if valid.MatchString(incoming) {
		return incoming
	}
	return Generate()
}

// Middleware puts the trace ID in the request context and the response header.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := AcceptOrGenerate(r.Header.Get(Header))
		w.Header().Set(Header, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), key{}, id)))
	})
}

// FromContext returns the request's trace ID, or "" outside a request.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}

// LogHandler adds traceId to every record logged with a request context
// (slog.InfoContext and friends), the way MDC does for Slf4j.
type LogHandler struct{ slog.Handler }

func (h LogHandler) Handle(ctx context.Context, rec slog.Record) error {
	if id := FromContext(ctx); id != "" {
		rec.AddAttrs(slog.String("traceId", id))
	}
	return h.Handler.Handle(ctx, rec)
}

func (h LogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return LogHandler{h.Handler.WithAttrs(attrs)}
}

func (h LogHandler) WithGroup(name string) slog.Handler {
	return LogHandler{h.Handler.WithGroup(name)}
}
