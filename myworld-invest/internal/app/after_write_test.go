package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

func TestAfterWriteTellsOnlyAfterASavedChange(t *testing.T) {
	var told []string
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	answer := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
	}
	/* mounted the way Mount does it: With, then a handler's Route */
	r.With(afterWrite(func(userID string) { told = append(told, userID) })).Route("/things", func(r chi.Router) {
		r.Get("/", answer(200))
		r.Post("/", answer(200))
		r.Put("/{id}", answer(400))
		r.Delete("/{id}", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) })
		r.Patch("/{id}", func(http.ResponseWriter, *http.Request) {})
	})
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/things/", 0}, {"POST", "/things/", 1}, {"PUT", "/things/a", 1}, {"DELETE", "/things/a", 2}, {"PATCH", "/things/a", 3},
	} {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.Header.Set(authheader.HeaderUserID, "u1")
		req.Header.Set(authheader.HeaderUserRole, "USER")
		r.ServeHTTP(httptest.NewRecorder(), req)
		if len(told) != c.want {
			t.Fatalf("%s %s: told %d times, want %d", c.method, c.path, len(told), c.want)
		}
	}
	for _, id := range told {
		if id != "u1" {
			t.Fatalf("told about %q", id)
		}
	}
}
