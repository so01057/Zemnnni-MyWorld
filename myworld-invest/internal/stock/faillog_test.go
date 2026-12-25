package stock

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

func TestFailKindNamesTheFailureWithoutTheBody(t *testing.T) {
	for want, err := range map[string]error{
		"http-503": &httpx.StatusError{Status: 503, Body: "upstream said something"},
		"canceled": context.Canceled,
		"timeout":  context.DeadlineExceeded,
		"response": errNoArea,
		"connect":  &timeoutless{},
	} {
		if kind, _ := failKind(err); kind != want {
			t.Errorf("failKind(%v) = %s, want %s", err, kind, want)
		}
	}
	if _, status := failKind(errors.Join(errors.New("wrapped"), &httpx.StatusError{Status: 429})); status != 429 {
		t.Errorf("status = %d", status)
	}
}

// timeoutless is a network error that is not a timeout.
type timeoutless struct{}

func (*timeoutless) Error() string   { return "connection refused" }
func (*timeoutless) Timeout() bool   { return false }
func (*timeoutless) Temporary() bool { return false }

func TestNaverFailureLogsKindOnceAMinuteWithoutTheBody(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	const upstreamText = "naver-error-page-text"
	var status atomic.Int32
	status.Store(http.StatusServiceUnavailable)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(status.Load()))
		_, _ = w.Write([]byte(upstreamText))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	svc := NewDetailService(masters{}, srv.URL, srv.URL)
	svc.naverLog.now = func() time.Time { return now }
	lines := func() []string {
		var out []string
		for _, l := range strings.Split(logs.String(), "\n") {
			if strings.Contains(l, "Naver API 호출 실패") {
				out = append(out, l)
			}
		}
		return out
	}
	ask := func(code string) {
		if q, err := svc.Quote(context.Background(), code); err != nil || q.CurrentPrice != nil {
			t.Fatalf("quote = %+v, %v", q, err)
		}
	}

	for _, code := range []string{"000001", "000002", "000003", "000001"} {
		ask(code)
	}
	got := lines()
	if len(got) != 1 || !strings.Contains(got[0], "kind=http-503") || !strings.Contains(got[0], "status=503") ||
		strings.Contains(got[0], "repeated") {
		t.Fatalf("lines = %q", got)
	}

	/* another kind is logged right away, and does not reset the first */
	status.Store(http.StatusTooManyRequests)
	ask("000001")
	status.Store(http.StatusServiceUnavailable)
	ask("000001")
	if got = lines(); len(got) != 2 || !strings.Contains(got[1], "kind=http-429") {
		t.Fatalf("lines = %q", got)
	}

	now = now.Add(failLogEvery)
	ask("000002")
	if got = lines(); len(got) != 3 || !strings.Contains(got[2], "kind=http-503") || !strings.Contains(got[2], "repeated=4") {
		t.Fatalf("lines = %q", got)
	}
	if strings.Contains(logs.String(), upstreamText) {
		t.Fatalf("the upstream body reached the log: %s", logs.String())
	}
}
