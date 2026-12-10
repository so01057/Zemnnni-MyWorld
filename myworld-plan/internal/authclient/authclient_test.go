package authclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDisplayNameOrder(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/users/01hqp15known00000000000000/nickname":
			_, _ = w.Write([]byte(`{"success":true,"data":"재민"}`))
		case "/api/v1/users/01hqp15blank00000000000000/nickname":
			_, _ = w.Write([]byte(`{"success":true,"data":null}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()
	c := New(ts.URL)
	ctx := context.Background()
	nick := "별명"
	if got := c.DisplayName(ctx, "01hqp15known00000000000000", &nick); got != "별명" {
		t.Fatalf("calendar nickname first: %q", got)
	}
	if got := c.DisplayName(ctx, "01hqp15known00000000000000", nil); got != "재민" {
		t.Fatalf("account nickname: %q", got)
	}
	if got := c.DisplayName(ctx, "01hqp15blank00000000000000", nil); got != "멤버 0000" {
		t.Fatalf("fallback: %q", got)
	}
	if got := New("http://127.0.0.1:1").DisplayName(ctx, "01hqp15userabcd", nil); got != "멤버 ABCD" {
		t.Fatalf("auth down: %q", got)
	}
	if Fallback("ab") != "멤버 AB" {
		t.Fatal("short id")
	}
}
