package response

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A made-up value. Not a real token.
const fakeValue = "FAKE-token_0123456789abcdefXYZ"

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestFailLogsRedactedPathAndKeepsTheBody(t *testing.T) {
	buf := captureLog(t)
	target := "/pending/" + fakeValue + "/boom"
	r := httptest.NewRequest(http.MethodGet, target+"?code="+fakeValue+"&page=3", nil)
	w := httptest.NewRecorder()

	Fail(w, r, errors.New("boom"))

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("log line: %v: %s", err, buf.String())
	}
	if rec["route"] != "GET /pending/{redacted}/boom" || rec["msg"] != "[response] unhandled error" || rec["error"] != "boom" {
		t.Errorf("log = %v", rec)
	}
	if s := buf.String(); strings.Contains(s, fakeValue) || strings.Contains(s, "page=3") {
		t.Errorf("log holds the token or the query: %s", s)
	}

	var p Problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusInternalServerError || p.Code != "COMMON500" || p.Instance != target {
		t.Errorf("status = %d, problem = %+v", w.Code, p)
	}
}

func TestFailKeepsShortPathsAndDoesNotLogKnownErrors(t *testing.T) {
	buf := captureLog(t)
	r := httptest.NewRequest(http.MethodGet, "/api/v1/items/42", nil)

	Fail(httptest.NewRecorder(), r, errors.New("boom"))
	if !strings.Contains(buf.String(), `"route":"GET /api/v1/items/*"`) {
		t.Errorf("log = %s", buf.String())
	}

	buf.Reset()
	w := httptest.NewRecorder()
	Fail(w, r, ErrNotFound)
	if buf.Len() != 0 || w.Code != http.StatusNotFound {
		t.Errorf("status = %d, log = %s", w.Code, buf.String())
	}
}

// Debug lines are captured too, so a test sees the level a request was logged at.
func captureAllLevels(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestFailTellsClientCancelFromServerFailure(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, stop := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer stop()
	live := context.Background()
	wrapped := fmt.Errorf("load photo: %w", context.Canceled)

	cases := []struct {
		name   string
		ctx    context.Context
		err    error
		status int
		level  string
	}{
		{"canceled request and cancel error", canceled, context.Canceled, StatusClientClosedRequest, "DEBUG"},
		{"canceled request and wrapped cancel error", canceled, wrapped, StatusClientClosedRequest, "DEBUG"},
		{"live request and cancel error", live, wrapped, http.StatusInternalServerError, "ERROR"},
		{"canceled request and other error", canceled, errors.New("boom"), http.StatusInternalServerError, "ERROR"},
		{"canceled request and deadline error", canceled, context.DeadlineExceeded, http.StatusInternalServerError, "ERROR"},
		{"expired request and deadline error", expired, context.DeadlineExceeded, http.StatusInternalServerError, "ERROR"},
		{"expired request and cancel error", expired, context.Canceled, http.StatusInternalServerError, "ERROR"},
		{"canceled request and known error", canceled, ErrNotFound, http.StatusNotFound, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := captureAllLevels(t)
			r := httptest.NewRequest(http.MethodGet, "/api/v1/items/42", nil).WithContext(c.ctx)
			w := httptest.NewRecorder()

			Fail(w, r, c.err)

			if w.Code != c.status {
				t.Errorf("status = %d, want %d", w.Code, c.status)
			}
			if c.level == "" {
				if buf.Len() != 0 {
					t.Errorf("log = %s", buf.String())
				}
				return
			}
			var rec map[string]any
			if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
				t.Fatalf("want one log line: %v: %s", err, buf.String())
			}
			if rec["level"] != c.level {
				t.Errorf("level = %v, want %s", rec["level"], c.level)
			}
		})
	}
}

// The photo storage client is net/http, so a canceled call must still match
// context.Canceled both before the response arrives and while its body is read.
func TestHTTPClientCancelIsRecognized(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/body" {
			w.Header().Set("Content-Length", "10")
			w.(http.Flusher).Flush()
		}
		<-release
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/headers", nil)
	time.AfterFunc(50*time.Millisecond, cancel)
	if resp, err := srv.Client().Do(req); !errors.Is(err, context.Canceled) {
		t.Errorf("before the response: resp = %v, err = %v", resp, err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/body", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := io.ReadAll(resp.Body); !errors.Is(err, context.Canceled) {
		t.Errorf("while reading the body: err = %v", err)
	}
}
