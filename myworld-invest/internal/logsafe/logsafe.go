// Package logsafe turns a value that may carry what a user holds or watches into one that may be
// logged.
package logsafe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"
)

// Error names why something failed without any text of the error, which may hold an address with
// the stock in it, a response body, a value the database refused or a mail address: "http-503",
// "canceled", "timeout", "connect", "db-23505" (SQLSTATE), "smtp-550", and for anything else the
// type of the innermost error.
func Error(err error) string {
	var st interface {
		error
		HTTPStatus() int
	}
	var db *pgconn.PgError
	var mail *textproto.Error
	var netErr net.Error
	switch {
	case errors.As(err, &st):
		return "http-" + strconv.Itoa(st.HTTPStatus())
	case errors.As(err, &db):
		return "db-" + db.Code
	case errors.As(err, &mail):
		return "smtp-" + strconv.Itoa(mail.Code)
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.As(err, &netErr):
		return "connect"
	}
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}

// Country is a country as a caller sent it, cut to the ones the service knows: "KR", "US" or
// "other".
func Country(p *string) string {
	if p != nil && (*p == "KR" || *p == "US") {
		return *p
	}
	return "other"
}
