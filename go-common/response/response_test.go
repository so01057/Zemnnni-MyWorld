package response

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	if rec["path"] != "/pending/{redacted}/boom" || rec["msg"] != "[response] unhandled error" || rec["error"] != "boom" {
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
	if !strings.Contains(buf.String(), `"path":"/api/v1/items/42"`) {
		t.Errorf("log = %s", buf.String())
	}

	buf.Reset()
	w := httptest.NewRecorder()
	Fail(w, r, ErrNotFound)
	if buf.Len() != 0 || w.Code != http.StatusNotFound {
		t.Errorf("status = %d, log = %s", w.Code, buf.String())
	}
}
