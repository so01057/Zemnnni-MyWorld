package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCallCutsAFailedBodyAt64KBAndKeepsAGoodOne(t *testing.T) {
	long := strings.Repeat("x", 3*FailBodyMax)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		if r.URL.Path == "/short" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("no"))
			return
		}
		if r.URL.Path != "/ok" {
			w.WriteHeader(http.StatusForbidden)
		}
		_, _ = w.Write([]byte(long))
	}))
	defer srv.Close()

	raw, err := Call(context.Background(), http.MethodGet, srv.URL+"/ok", nil)
	if err != nil || len(raw) != len(long) {
		t.Fatalf("2xx body = %d bytes, err %v", len(raw), err)
	}

	var st *StatusError
	_, err = Call(context.Background(), http.MethodGet, srv.URL+"/refused", nil)
	if !errors.As(err, &st) || st.Status != http.StatusForbidden || len(st.Body) != FailBodyMax || st.ContentType != "text/plain" {
		t.Fatalf("long refusal: err %v", errLen(err))
	}

	_, err = Call(context.Background(), http.MethodGet, srv.URL+"/short", nil)
	if !errors.As(err, &st) || st.Body != "no" {
		t.Fatalf("short refusal: err %v", err)
	}
}

/* errLen keeps a failed assertion from printing a 64KB body */
func errLen(err error) any {
	var st *StatusError
	if errors.As(err, &st) {
		return []int{st.Status, len(st.Body)}
	}
	return err
}

func TestBrokerCallFollowsNoRedirectAndCallStillDoes(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("moved here"))
	}))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer srv.Close()

	var st *StatusError
	if _, err := BrokerCall(context.Background(), http.MethodGet, srv.URL, nil); !errors.As(err, &st) || st.Status != http.StatusFound {
		t.Fatalf("broker call: err %v, want HTTP 302", err)
	}
	/* market data and Kakao calls keep following */
	raw, err := Call(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil || string(raw) != "moved here" {
		t.Fatalf("call: %q, err %v", raw, err)
	}
}
