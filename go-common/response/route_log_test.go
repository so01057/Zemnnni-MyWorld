package response

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Made-up values that stand for the codes, slugs and numbers an address carries.
var addressValues = []string{"ZZTOP9", "made-up-slug", "4242"}

// routed builds the shape the services use: access middleware on an inline group, and routers
// mounted with Route inside it, two levels deep.
func routed(deny error, fail error) http.Handler {
	handler := func(w http.ResponseWriter, r *http.Request) { Fail(w, r, fail) }
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if deny != nil {
				Fail(w, r, deny)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	r := chi.NewRouter()
	r.Group(func(r chi.Router) {
		r.Use(guard)
		r.Route("/api/v1/invest/stocks", func(r chi.Router) {
			r.Get("/", handler)
			r.Get("/{code}", handler)
			r.Route("/{code}/notes", func(r chi.Router) {
				r.Delete("/{id}", handler)
			})
		})
		r.Get("/api/v1/codes/{groupCode}", handler)
	})
	return r
}

func logged(t *testing.T, h http.Handler, r *http.Request) (map[string]any, *httptest.ResponseRecorder) {
	t.Helper()
	buf := captureAllLevels(t)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	for _, v := range addressValues {
		if strings.Contains(buf.String(), v) {
			t.Errorf("log holds %q from the address: %s", v, buf.String())
		}
	}
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("log line: %v: %s", err, buf.String())
	}
	return rec, w
}

func TestFailLogsTheRouteNotTheAddress(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct{ name, method, target, inHandler, inMiddleware string }{
		{"mounted router", http.MethodGet, "/api/v1/invest/stocks/ZZTOP9?q=made-up-slug",
			"GET /api/v1/invest/stocks/{code}", "GET /api/v1/invest/*"},
		{"router inside a mounted router", http.MethodDelete, "/api/v1/invest/stocks/ZZTOP9/notes/4242",
			"DELETE /api/v1/invest/stocks/{code}/notes/{id}", "DELETE /api/v1/invest/*"},
		{"mount point itself", http.MethodGet, "/api/v1/invest/stocks",
			"GET /api/v1/invest/stocks", "GET /api/v1/invest/stocks"},
		{"value in the fourth segment", http.MethodGet, "/api/v1/codes/ZZTOP9",
			"GET /api/v1/codes/{groupCode}", "GET /api/v1/codes/{groupCode}"},
	}
	for _, c := range cases {
		for _, at := range []struct {
			name        string
			handler     http.Handler
			route, path string
		}{
			{"handler", routed(nil, boom), c.inHandler, c.target},
			{"middleware", routed(boom, nil), c.inMiddleware, c.target},
		} {
			t.Run(c.name+"/"+at.name, func(t *testing.T) {
				rec, w := logged(t, at.handler, httptest.NewRequest(c.method, at.path, nil))
				if rec["route"] != at.route || rec["level"] != "ERROR" || rec["error"] != "boom" {
					t.Errorf("log = %v, want route %q", rec, at.route)
				}
				var p Problem
				if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
					t.Fatal(err)
				}
				path, _, _ := strings.Cut(c.target, "?")
				if p.Instance != path {
					t.Errorf("instance = %q, want %q", p.Instance, path)
				}
			})
		}
	}
}

func TestFailLogsTheRouteOfACanceledRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, c := range []struct {
		name    string
		handler http.Handler
		route   string
	}{
		{"handler", routed(nil, context.Canceled), "GET /api/v1/invest/stocks/{code}"},
		{"middleware", routed(context.Canceled, nil), "GET /api/v1/invest/*"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/v1/invest/stocks/ZZTOP9", nil).WithContext(ctx)
			rec, w := logged(t, c.handler, r)
			if rec["route"] != c.route || rec["level"] != "DEBUG" || w.Code != StatusClientClosedRequest {
				t.Errorf("status = %d, log = %v, want route %q", w.Code, rec, c.route)
			}
		})
	}
}
