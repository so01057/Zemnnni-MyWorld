package reviews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
)

type memberSet map[string]bool

func (m memberSet) IsMember(_ context.Context, userID string) (bool, error) { return m[userID], nil }

func TestRequireMemberHoldsForAdminsToo(t *testing.T) {
	h := &Handler{members: memberSet{"user-member": true, "admin-member": true}}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	srv := authheader.Optional(h.requireMember(ok))
	cases := []struct {
		id, role string
		want     int
	}{
		{"", "", http.StatusUnauthorized},
		{"user-outsider", "USER", http.StatusForbidden},
		{"admin-outsider", "ADMIN", http.StatusForbidden},
		{"user-member", "USER", http.StatusNoContent},
		{"admin-member", "ADMIN", http.StatusNoContent},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/reviews", nil)
		if c.id != "" {
			req.Header.Set(authheader.HeaderUserID, c.id)
			req.Header.Set(authheader.HeaderUserRole, c.role)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.role, c.id, rec.Code, c.want)
		}
	}
}
