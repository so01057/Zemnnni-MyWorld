package authheader

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAdminAcceptsBothRoleForms(t *testing.T) {
	for role, want := range map[string]bool{"ADMIN": true, "ROLE_ADMIN": true, "admin": true, "USER": false, "ROLE_USER": false, "": false} {
		if got := (User{ID: "U", Role: role}).Admin(); got != want {
			t.Errorf("Admin(%q) = %v, want %v", role, got, want)
		}
	}
}

func TestTokenTimesReadUnixSeconds(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/stream", nil)
	r.Header.Set(HeaderUserTokenIat, "1766448000")
	r.Header.Set(HeaderUserTokenExp, "1766451600")

	issuedAt, ok := TokenIssuedAt(r)
	if !ok || !issuedAt.Equal(time.Unix(1766448000, 0)) {
		t.Errorf("TokenIssuedAt = %v, %v", issuedAt, ok)
	}
	expiresAt, ok := TokenExpiresAt(r)
	if !ok || !expiresAt.Equal(time.Unix(1766451600, 0)) {
		t.Errorf("TokenExpiresAt = %v, %v", expiresAt, ok)
	}
}

func TestTokenTimesIgnoreHeaderNameCase(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/stream", nil)
	r.Header.Set("x-user-token-iat", "1766448000")
	r.Header.Set("X-USER-TOKEN-EXP", "1766451600")

	if _, ok := TokenIssuedAt(r); !ok {
		t.Error("TokenIssuedAt did not read a lower-case header name")
	}
	if _, ok := TokenExpiresAt(r); !ok {
		t.Error("TokenExpiresAt did not read an upper-case header name")
	}
}

func TestTokenTimesUnknownWhenMissing(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/stream", nil)

	if issuedAt, ok := TokenIssuedAt(r); ok || !issuedAt.IsZero() {
		t.Errorf("TokenIssuedAt = %v, %v, want zero and false", issuedAt, ok)
	}
	if expiresAt, ok := TokenExpiresAt(r); ok || !expiresAt.IsZero() {
		t.Errorf("TokenExpiresAt = %v, %v, want zero and false", expiresAt, ok)
	}
}

func TestTokenTimesUnknownWhenNotPlainSeconds(t *testing.T) {
	for _, raw := range []string{
		"", " ", "abc", "1766448000abc", "-1766448000", "+1766448000", " 1766448000", "1766448000 ",
		"1766448000.5", "1.7e9", "0x10", "0", "00", "253402300800", "99999999999999999999999999",
		"1766448000,1766451600", "\uff11\uff12\uff13",
	} {
		r := httptest.NewRequest(http.MethodGet, "/stream", nil)
		r.Header.Set(HeaderUserTokenIat, raw)
		r.Header.Set(HeaderUserTokenExp, raw)

		if issuedAt, ok := TokenIssuedAt(r); ok || !issuedAt.IsZero() {
			t.Errorf("TokenIssuedAt(%q) = %v, %v, want zero and false", raw, issuedAt, ok)
		}
		if expiresAt, ok := TokenExpiresAt(r); ok || !expiresAt.IsZero() {
			t.Errorf("TokenExpiresAt(%q) = %v, %v, want zero and false", raw, expiresAt, ok)
		}
	}
}

func TestTokenTimesUnknownWhenRepeated(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/stream", nil)
	r.Header.Add(HeaderUserTokenIat, "1766448000")
	r.Header.Add(HeaderUserTokenIat, "1766448000")
	r.Header.Add(HeaderUserTokenExp, "1766451600")
	r.Header.Add("x-user-token-exp", "9999999999")

	if _, ok := TokenIssuedAt(r); ok {
		t.Error("TokenIssuedAt accepted a repeated header")
	}
	if _, ok := TokenExpiresAt(r); ok {
		t.Error("TokenExpiresAt accepted a repeated header")
	}
}
