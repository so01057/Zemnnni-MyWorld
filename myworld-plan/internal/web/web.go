// Package web holds the small HTTP helpers every plan handler shares: read the JSON body,
// write the success envelope or the problem, read query values.
package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/jtime"
)

// Reply writes {"success":true,"data":out} or the error as problem+json.
func Reply(w http.ResponseWriter, r *http.Request, out any, err error) {
	if err != nil {
		response.Fail(w, r, err)
		return
	}
	response.OK(w, out)
}

// Done writes the success envelope with null data, Java's ApiResponse.success(null).
func Done(w http.ResponseWriter, r *http.Request, err error) { Reply(w, r, nil, err) }

// Decode reads the JSON body into v. A missing or broken body is COMMON400, as Spring
// answered for an unreadable @RequestBody.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

// UserID is the signed-in user's ID (the routes sit behind authheader.RequireUser).
func UserID(r *http.Request) string { return authheader.From(r.Context()).ID }

// QueryDate reads a required ?name=2026-12-10.
func QueryDate(r *http.Request, name string) (time.Time, bool) {
	t, err := jtime.ParseDate(r.URL.Query().Get(name))
	return t, err == nil
}

// QueryDateTime reads a required ?name=2026-12-10T00:00:00.
func QueryDateTime(r *http.Request, name string) (time.Time, bool) {
	t, err := jtime.ParseDateTime(r.URL.Query().Get(name))
	return t, err == nil
}

// QueryString reads an optional query value; nil when it is absent.
func QueryString(r *http.Request, name string) *string {
	if !r.URL.Query().Has(name) {
		return nil
	}
	v := strings.TrimSpace(r.URL.Query().Get(name))
	return &v
}
