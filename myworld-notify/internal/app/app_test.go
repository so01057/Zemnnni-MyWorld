package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"

	"github.com/so01057/Zemnnni-MyWorld/myworld-notify/internal/platform"
)

/* The stream is signed-in only, and a token in the query is not a way in: the user comes from the gateway's header alone. */
func TestStreamNeedsTheGatewaysUserHeader(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer func() { _ = rdb.Close() }()
	h := New(nil, rdb, platform.Config{}).Handler
	for _, target := range []string{BasePath + "/stream", BasePath + "/stream?access_token=made-up"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "COMMON401") {
			t.Fatalf("GET %s = %d %s, want 401 COMMON401", target, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, BasePath+"/stream", nil))
	if rec.Code != http.StatusMethodNotAllowed || !strings.Contains(rec.Body.String(), "COMMON405") {
		t.Fatalf("POST stream = %d %s, want 405 COMMON405", rec.Code, rec.Body.String())
	}
}
