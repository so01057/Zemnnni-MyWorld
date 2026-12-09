package membership

import "testing"

func TestMatchPath(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"/api/v1/portfolios/**", "/api/v1/portfolios", true},
		{"/api/v1/portfolios/**", "/api/v1/portfolios/01ABC", true},
		{"/api/v1/portfolios/**", "/api/v1/portfolios/01ABC/toggle-status", true},
		{"/api/v1/portfolios/**", "/api/v1/portfolio", false},
		{"/health", "/health", true},
		{"/health", "/health/x", false},
		{"/**/admin/**", "/api/v1/portfolio/admin/grades", true},
		{"/**/admin/**", "/api/v1/portfolio/admin", true},
		{"/**/admin/**", "/admin", true},
		{"/**/admin/**", "/api/v1/administrator/x", false},
		{"/api/v1/codes/*", "/api/v1/codes/LINK_TYPE", true},
		{"/api/v1/codes/*", "/api/v1/codes/LINK_TYPE/x", false},
		{"/api/v1/*/status", "/api/v1/membership/status", true},
		{"/api/v1/{id}/x", "/api/v1/abc/x", true},
		{"/api/v1/ab?", "/api/v1/abc", true},
	}
	for _, c := range cases {
		if got := MatchPath(c.pattern, c.path); got != c.want {
			t.Errorf("MatchPath(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}
