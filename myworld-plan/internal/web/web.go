// Package web holds the small HTTP helpers every plan handler shares: read the JSON body,
// write the success envelope or the problem, read query values.
package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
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
// answered for an unreadable @RequestBody. So is a body with a NUL character in any of its text,
// which Postgres cannot store; the check is here so no field needs its own.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var body json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || hasNUL(body) || json.Unmarshal(body, v) != nil {
		response.Fail(w, r, response.ErrInvalidRequest)
		return false
	}
	return true
}

/*
 * hasNUL reports whether any string or key of the JSON value holds a NUL, at any depth. JSON can
 * only write one as the escape \u0000, so a body without those characters is not read again; with
 * them, the tokens tell a NUL from an escaped backslash before "u0000".
 */
func hasNUL(body []byte) bool {
	if !bytes.Contains(body, []byte(`\u0000`)) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if s, ok := tok.(string); ok && !Storable(s) {
			return true
		}
	}
}

// Storable reports whether Postgres can store s as text: valid UTF-8 without a NUL. Decode has
// checked JSON bodies; text read another way (a multipart field) goes through it.
func Storable(s string) bool { return utf8.ValidString(s) && !strings.ContainsRune(s, 0) }

// UserID is the signed-in user's ID (the routes sit behind authheader.RequireUser).
func UserID(r *http.Request) string { return authheader.From(r.Context()).ID }

/* maxIDLen is the width of every id column, varchar(26). */
const maxIDLen = 26

// ID returns s when it can be a stored ID, "" otherwise. Lookups treat "" as an ID that does not
// exist, so a malformed ID gets the same answer as a missing one and never reaches Postgres,
// which fails on a NUL or broken UTF-8. IDs are ULIDs, but the columns only bound the length, so
// a shorter one passes.
func ID(s string) string {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxIDLen || strings.ContainsFunc(s, unicode.IsControl) {
		return ""
	}
	return s
}

// PathID reads the {name} path value through ID.
func PathID(r *http.Request, name string) string { return ID(chi.URLParam(r, name)) }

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
