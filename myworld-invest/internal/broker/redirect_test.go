package broker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

/*
A broker that answers a token issue or a REST call with a redirect: the call fails with that
status and no request goes to the address it named. Every value here is made up.
*/
func TestBrokerCallsFollowNoRedirect(t *testing.T) {
	var elsewhereHits atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhereHits.Add(1)
		_, _ = w.Write([]byte(`{"access_token":"E1","expires_in":3600}`))
	}))
	defer elsewhere.Close()

	paths := &Paths{}
	paths.Load(DefaultConfigs)
	acct := "1234567801"
	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, step := range []string{"token", "rest"} {
			t.Run(fmt.Sprintf("%d %s", status, step), func(t *testing.T) {
				var redirected atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if step == "rest" && r.URL.Path == "/oauth2/token" {
						_, _ = w.Write([]byte(`{"access_token":"T1","expires_in":3600}`))
						return
					}
					redirected.Add(1)
					http.Redirect(w, r, elsewhere.URL+r.URL.RequestURI(), status)
				}))
				defer srv.Close()
				before := elsewhereHits.Load()

				_, err := NewTossClient(srv.URL, paths).FetchBalance(context.Background(), "test-app-key", "test-app-secret", &acct)
				var api *APIError
				if !errors.As(err, &api) || api.Status != status {
					t.Fatalf("err = %v, want a broker failure with HTTP %d", err, status)
				}
				if redirected.Load() == 0 {
					t.Fatal("the broker never answered with a redirect")
				}
				if n := elsewhereHits.Load() - before; n != 0 {
					t.Fatalf("%d requests went to the redirect address, want none", n)
				}
			})
		}
	}
}
