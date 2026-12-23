// Package authheader reads the user the gateway already verified. Go services never parse
// JWTs (lint rule jwt-verify-only-in-gateway): the gateway checks the token, strips any
// X-User-* headers the client sent, and sets them from the token.
//
// Java counterpart: com.zemnnni.common.auth.HeaderAuthenticationFilter and AuthUser.
package authheader

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Header names shared with the gateway (AuthConstants and JwtAuthorizationFilter on the Java side).
const (
	HeaderUserID   = "X-User-Id"
	HeaderUserRole = "X-User-Role"
	// HeaderUserTokenIat and HeaderUserTokenExp carry the token's iat and exp claims as Unix seconds.
	HeaderUserTokenIat = "X-User-Token-Iat"
	HeaderUserTokenExp = "X-User-Token-Exp"
)

// maxTokenUnixSeconds is 9999-12-31T23:59:59Z. A larger value is not a real token time.
const maxTokenUnixSeconds = 253402300799

// Roles match RoleCode in myworld-common.
const (
	RoleUser  = "USER"
	RoleAdmin = "ADMIN"
)

// User is the signed-in user. The zero value means anonymous.
type User struct {
	ID   string
	Role string
}

// SignedIn reports whether the request carried a verified user.
func (u User) SignedIn() bool { return u.ID != "" }

// Admin reports whether the user has the ADMIN role. Like the Java RoleCode.isAdmin it also
// accepts the ROLE_ADMIN form, which internal callers and tests send.
func (u User) Admin() bool {
	return strings.EqualFold(strings.TrimPrefix(strings.ToUpper(u.Role), "ROLE_"), RoleAdmin)
}

type key struct{}

// Optional reads the headers when present and lets every request through. Public
// services (the blog) use it: anonymous users get the zero User.
func Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := User{ID: r.Header.Get(HeaderUserID), Role: r.Header.Get(HeaderUserRole)}
		if u.ID == "" {
			u = User{}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), key{}, u)))
	})
}

// RequireUser answers 401 unless a user is signed in. Use it after Optional.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !From(r.Context()).SignedIn() {
			response.Fail(w, r, response.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin answers 401 for anonymous users and 403 for non-admins.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := From(r.Context())
		switch {
		case !u.SignedIn():
			response.Fail(w, r, response.ErrUnauthorized)
		case !u.Admin():
			response.Fail(w, r, response.ErrForbidden)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// From returns the request's user, or the zero User when there is none.
func From(ctx context.Context) User {
	u, _ := ctx.Value(key{}).(User)
	return u
}

// TokenIssuedAt returns when the token that authenticated the request was issued (its iat
// claim). ok is false when the gateway sent no usable value: treat the time as unknown.
// A service holding a long-lived connection compares it with the user's logout time.
func TokenIssuedAt(r *http.Request) (issuedAt time.Time, ok bool) {
	return tokenTime(r, HeaderUserTokenIat)
}

// TokenExpiresAt returns when the token that authenticated the request expires (its exp
// claim). ok is false when the gateway sent no usable value: treat the time as unknown.
// A service holding a long-lived connection closes it at this time.
func TokenExpiresAt(r *http.Request) (expiresAt time.Time, ok bool) {
	return tokenTime(r, HeaderUserTokenExp)
}

// tokenTime reads one Unix-seconds header. The gateway sets exactly one value of plain
// digits, so anything else (missing, repeated, signed, spaced, fractional, zero, out of
// range) is unknown rather than an error.
func tokenTime(r *http.Request, header string) (time.Time, bool) {
	values := r.Header.Values(header)
	if len(values) != 1 {
		return time.Time{}, false
	}
	raw := values[0]
	if raw == "" {
		return time.Time{}, false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return time.Time{}, false
		}
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds <= 0 || seconds > maxTokenUnixSeconds {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0), true
}
