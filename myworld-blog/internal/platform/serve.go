package platform

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"syscall"
	"time"
)

const (
	// recvBufferBytes is the receive buffer asked for on every connection. Linux books twice this.
	recvBufferBytes = 32 << 10
	// bodyReadTimeout is how long a request body may take to arrive.
	bodyReadTimeout = 30 * time.Second
)

// Listen opens the service's TCP listener. The receive buffer is set before listening, so every
// accepted connection inherits it. Multipath TCP is off because it keeps its own socket options.
func Listen(ctx context.Context, addr string) (net.Listener, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var optErr error
		if err := c.Control(func(fd uintptr) { optErr = setRecvBuffer(fd, recvBufferBytes) }); err != nil {
			return err
		}
		return optErr
	}}
	lc.SetMultipathTCP(false)
	return lc.Listen(ctx, "tcp", addr)
}

// LimitBody bounds how a request body is received: it must arrive within bodyReadTimeout, and a
// request answered before its body was read to the end closes its connection right after the
// answer. Requests without a body pass through untouched, and nothing limits the response time.
func LimitBody(next http.Handler) http.Handler { return limitBody(next, bodyReadTimeout) }

func limitBody(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		body := &trackedBody{ReadCloser: r.Body, conn: http.NewResponseController(w)}
		// Set before the handler runs, so a handler can still choose a shorter limit.
		// net/http lifts it when the body ends, so it does not limit the handler.
		body.setDeadline(time.Now().Add(timeout))
		lw := &limitedWriter{ResponseWriter: w, body: body}
		defer func() {
			if !body.eof {
				lw.closeIfUnread()
				// net/http reads what is left of the body after the handler. A passed deadline
				// ends that read at once.
				body.setDeadline(time.Now().Add(-time.Second))
			}
		}()
		r.Body = body
		next.ServeHTTP(lw, r)
	})
}

// trackedBody remembers whether the body was read to its end.
type trackedBody struct {
	io.ReadCloser
	conn *http.ResponseController
	eof  bool
}

func (b *trackedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.eof = true
	}
	return n, err
}

func (b *trackedBody) setDeadline(t time.Time) {
	if err := b.conn.SetReadDeadline(t); err != nil {
		slog.Warn("[platform] 본문 읽기 제한 시간을 바꾸지 못함", "err", err)
	}
}

// limitedWriter adds "Connection: close" to an answer that starts before the body's end.
type limitedWriter struct {
	http.ResponseWriter
	body *trackedBody
}

func (w *limitedWriter) closeIfUnread() {
	if !w.body.eof {
		w.Header().Set("Connection", "close")
	}
}

func (w *limitedWriter) WriteHeader(status int) {
	w.closeIfUnread()
	w.ResponseWriter.WriteHeader(status)
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.closeIfUnread()
	return w.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the server's own writer.
func (w *limitedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
