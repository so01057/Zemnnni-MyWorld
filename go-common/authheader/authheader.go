// Package authheader reads the user the gateway already verified. Go services never parse
// JWTs (lint rule jwt-verify-only-in-gateway): the gateway checks the token, strips any
// X-User-* headers the client sent, and sets them from the token.
//
// Java counterpart: com.zemnnni.common.auth.HeaderAuthenticationFilter and AuthUser.
package authheader

import (
	"context"
	"net/http"
	"strings"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"
)

// Header names shared with the gateway (AuthConstants on the Java side).
const (
	HeaderUserID   = "X-User-Id"
	HeaderUserRole = "X-User-Role"
)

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
