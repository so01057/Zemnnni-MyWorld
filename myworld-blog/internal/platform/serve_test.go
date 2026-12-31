package platform

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const testTimeout = 300 * time.Millisecond

// serve runs h behind the real listener and body limit and returns its address.
func serve(t *testing.T, h http.HandlerFunc, timeout time.Duration) string {
	t.Helper()
	ln, err := Listen(t.Context(), "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: limitBody(h, timeout)}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

type client struct {
	t    *testing.T
	conn net.Conn
	r    *bufio.Reader
}

func dial(t *testing.T, addr string) *client {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	return &client{t: t, conn: conn, r: bufio.NewReader(conn)}
}

func (c *client) send(raw string) {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, raw); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) answer() (*http.Response, string) {
	c.t.Helper()
	resp, err := http.ReadResponse(c.r, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp, string(b)
}

func (c *client) wantClosed() {
	c.t.Helper()
	if _, err := c.r.ReadByte(); err != io.EOF {
		c.t.Fatalf("after the answer: %v, want EOF", err)
	}
}

func TestUnreadBodyClosesConnectionAfterAnswer(t *testing.T) {
	for name, answer := range map[string]string{"short": "ok", "long": strings.Repeat("a", 64<<10)} {
		for kind, body := range map[string]string{
			"length":  "Content-Length: 1000\r\n\r\npart",
			"chunked": "Transfer-Encoding: chunked\r\n\r\n4\r\npart\r\n",
		} {
			t.Run(name+" "+kind, func(t *testing.T) {
				// The body limit is far longer than the client waits, so only the close can end this.
				addr := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, answer) }, time.Minute)
				c := dial(t, addr)
				c.send("GET / HTTP/1.1\r\nHost: test\r\n" + body)
				resp, got := c.answer()
				if got != answer || !resp.Close {
					t.Fatalf("answer of %d bytes, close = %v", len(got), resp.Close)
				}
				c.wantClosed()
			})
		}
	}
}

func TestConnectionIsReusedWhenNothingIsLeftUnread(t *testing.T) {
	addr := serve(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	}, testTimeout)
	c := dial(t, addr)
	for range 2 {
		c.send("GET / HTTP/1.1\r\nHost: test\r\n\r\n")
		if resp, _ := c.answer(); resp.Close {
			t.Fatal("a request without a body must keep its connection")
		}
		c.send("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 4\r\n\r\nbody")
		if resp, got := c.answer(); resp.Close || got != "body" {
			t.Fatalf("a fully read body: close = %v, answer = %q", resp.Close, got)
		}
		time.Sleep(testTimeout + 100*time.Millisecond)
	}
}

func TestBodyMustArriveInTime(t *testing.T) {
	addr := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	}, testTimeout)
	c := dial(t, addr)
	c.send("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 1000\r\n\r\npart")
	if resp, _ := c.answer(); resp.StatusCode != http.StatusBadRequest || !resp.Close {
		t.Fatalf("status = %d, close = %v", resp.StatusCode, resp.Close)
	}
	c.wantClosed()
}

func TestResponseTimeIsNotLimited(t *testing.T) {
	addr := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
			w.WriteHeader(http.StatusInternalServerError)
		case <-time.After(2 * testTimeout):
			w.WriteHeader(http.StatusNoContent)
		}
	}, testTimeout)
	c := dial(t, addr)
	c.send("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 4\r\n\r\nbody")
	if resp, _ := c.answer(); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestAnswerArrivesWhenALargeBodyIsLeftUnread(t *testing.T) {
	addr := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "login")
	}, time.Minute)
	for _, size := range []int{100, 20 << 10, 200 << 10, 1 << 20} {
		c := dial(t, addr)
		// The body is sent beside the read, as the gateway does. Sending may fail once the server closes.
		go func() {
			_, _ = io.WriteString(c.conn, "POST / HTTP/1.1\r\nHost: test\r\nContent-Length: "+strconv.Itoa(size)+"\r\n\r\n"+strings.Repeat("a", size))
		}()
		if resp, got := c.answer(); resp.StatusCode != http.StatusUnauthorized || got != "login" || !resp.Close {
			t.Fatalf("%d bytes: status = %d, answer = %q, close = %v", size, resp.StatusCode, got, resp.Close)
		}
	}
}

func TestLargeBodyIsReadWhole(t *testing.T) {
	addr := serve(t, func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, strconv.FormatInt(n, 10)+" "+strconv.FormatBool(err == nil))
	}, 5*time.Second)
	c := dial(t, addr)
	c.send("POST / HTTP/1.1\r\nHost: test\r\nContent-Length: " + strconv.Itoa(1<<20) + "\r\n\r\n" + strings.Repeat("a", 1<<20))
	if resp, got := c.answer(); got != "1048576 true" || resp.Close {
		t.Fatalf("answer = %q, close = %v", got, resp.Close)
	}
}
