// Package logsafe turns a value that may carry what a user holds or watches into one that may be
// logged.
package logsafe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/puddle/v2"
	"github.com/oklog/ulid/v2"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
)

// Error names why something failed without any text of the error, which may hold an address with
// the stock in it, a response body, a value the database refused or a mail address: "http-503",
// "broker-unavailable" (a broker failure without a status, by its kind), "db-23505" (SQLSTATE),
// "smtp-550", "decrypt", "no-rows", "db-closed", "canceled", "dns", "tls", "timeout", "eof" (an
// answer cut off), "connect", and for anything else the type of the innermost error.
func Error(err error) string {
	var broker interface {
		error
		Failure() (status int, kind string)
	}
	var st interface {
		error
		HTTPStatus() int
	}
	var db *pgconn.PgError
	var mail *textproto.Error
	var netErr net.Error
	var dns *net.DNSError
	switch {
	case errors.As(err, &broker):
		status, kind := broker.Failure()
		if status != 0 {
			return "http-" + strconv.Itoa(status)
		}
		return "broker-" + strings.ToLower(kind)
	case errors.As(err, &st):
		return "http-" + strconv.Itoa(st.HTTPStatus())
	case errors.As(err, &db):
		return "db-" + db.Code
	case errors.As(err, &mail):
		return "smtp-" + strconv.Itoa(mail.Code)
	case errors.Is(err, crypto.ErrDecrypt):
		return "decrypt"
	case errors.Is(err, pgx.ErrNoRows):
		return "no-rows"
	case errors.Is(err, puddle.ErrClosedPool), errors.Is(err, pgconn.ErrConnClosed), errors.Is(err, pgx.ErrTxClosed):
		return "db-closed"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &dns):
		return "dns"
	case isTLS(err):
		return "tls"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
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

// isTLS is a failed handshake or a broken TLS stream: a certificate this side refuses, an answer
// that is not TLS, or an alert, which crypto/tls reports as a "local error" or "remote error".
func isTLS(err error) bool {
	var verify *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var authority x509.UnknownAuthorityError
	var host x509.HostnameError
	var invalid x509.CertificateInvalidError
	var op *net.OpError
	return errors.As(err, &verify) || errors.As(err, &record) || errors.As(err, &authority) ||
		errors.As(err, &host) || errors.As(err, &invalid) ||
		errors.As(err, &op) && (op.Op == "local error" || op.Op == "remote error")
}

// Country is a country as a caller sent it, cut to the ones the service knows: "KR", "US" or
// "other".
func Country(p *string) string {
	if p != nil && (*p == "KR" || *p == "US") {
		return *p
	}
	return "other"
}

// ULID is an id a caller wrote in an address, kept only when it is a ULID in its canonical
// upper-case form; anything else is "other", since it could say anything.
func ULID(raw string) string {
	id, err := ulid.ParseStrict(raw)
	if err != nil || id.String() != raw {
		return "other"
	}
	return raw
}
