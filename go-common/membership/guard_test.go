package membership

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// guardWith builds a Guard whose policy cache is already filled, so no database is needed for
// the levels that do not look up membership.
func guardWith(policies ...Policy) *Guard {
	return &Guard{tables: Tables{Member: "m", Policy: "p", Grade: "g"}, defaultLevel: Authenticated,
		ttl: time.Hour, policies: policies, loadedAt: time.Now()}
}

func run(g *Guard, method, path string, u authheader.User) error {
	r := httptest.NewRequest(method, path, nil)
	if u.ID != "" {
		r.Header.Set(authheader.HeaderUserID, u.ID)
		r.Header.Set(authheader.HeaderUserRole, u.Role)
	}
	var got error
	authheader.Optional(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = g.check(r) })).
		ServeHTTP(httptest.NewRecorder(), r)
	return got
}

var (
	anon  = authheader.User{}
	user  = authheader.User{ID: "U1", Role: authheader.RoleUser}
	admin = authheader.User{ID: "A1", Role: authheader.RoleAdmin}
)

func TestGuardLevels(t *testing.T) {
	g := guardWith(
		Policy{ID: "1", PathPattern: "/api/v1/tech-stacks/**", HTTPMethod: "GET", AccessLevel: Public},
		Policy{ID: "2", PathPattern: "/api/v1/vip/**", HTTPMethod: "ANY", AccessLevel: ServiceGrade},
		Policy{ID: "3", PathPattern: "/api/v1/portfolio/admin/**", HTTPMethod: "ANY", AccessLevel: Public},
	)
	cases := []struct {
		name   string
		method string
		path   string
		u      authheader.User
		want   error
	}{
		{"public path", "GET", "/api/v1/tech-stacks", anon, nil},
		{"public only for GET", "POST", "/api/v1/tech-stacks", anon, response.ErrUnauthorized},
		{"default needs sign-in", "GET", "/api/v1/anything", anon, response.ErrUnauthorized},
		{"default lets a user in", "GET", "/api/v1/anything", user, nil},
		{"admin segment wins over a public policy", "GET", "/api/v1/portfolio/admin/grades", user, ErrAdminRequired},
		{"admin passes the admin path", "GET", "/api/v1/portfolio/admin/grades", admin, nil},
		{"grade policy without a grade is refused", "GET", "/api/v1/vip/x", user, ErrGradeMisconfig},
		{"admin skips the grade check", "GET", "/api/v1/vip/x", admin, nil},
	}
	for _, c := range cases {
		if got := run(g, c.method, c.path, c.u); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFirstMatchingPolicyInSortOrderWins(t *testing.T) {
	g := guardWith(
		Policy{ID: "1", PathPattern: "/api/v1/codes/**", HTTPMethod: "ANY", AccessLevel: Public},
		Policy{ID: "2", PathPattern: "/api/v1/**", HTTPMethod: "ANY", AccessLevel: Admin},
	)
	if level, p := g.Resolve(context.Background(), "GET", "/api/v1/codes/LINK_TYPE"); level != Public || p.ID != "1" {
		t.Fatalf("level = %s, policy = %+v", level, p)
	}
	if level, _ := g.Resolve(context.Background(), "GET", "/api/v1/other"); level != Admin {
		t.Fatalf("level = %s", level)
	}
}

func TestNewRejectsBadTableNames(t *testing.T) {
	if _, err := New(nil, Tables{Member: "pf_member; DROP", Policy: "p", Grade: "g"}, Authenticated, time.Second); err == nil {
		t.Fatal("bad table name accepted")
	}
	if _, err := New(nil, Tables{Member: "m", Policy: "p", Grade: "g"}, "NOPE", time.Second); err == nil {
		t.Fatal("bad default level accepted")
	}
}

func TestLocalTimeLooksLikeJackson(t *testing.T) {
	cases := map[time.Time]string{
		time.Date(2026, 12, 9, 2, 0, 22, 123456000, time.UTC): `"2026-12-09T02:00:22.123456"`,
		time.Date(2026, 12, 9, 2, 0, 22, 0, time.UTC):         `"2026-12-09T02:00:22"`,
		time.Date(2026, 12, 9, 2, 0, 22, 500000000, time.UTC): `"2026-12-09T02:00:22.5"`,
	}
	for in, want := range cases {
		b, _ := LocalTime(in).MarshalJSON()
		if string(b) != want {
			t.Errorf("%v → %s, want %s", in, b, want)
		}
	}
}
