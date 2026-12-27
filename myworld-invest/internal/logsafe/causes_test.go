package logsafe_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/puddle/v2"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

/* A test package of its own: broker imports logsafe through httpx. */

/* Each name is found through a wrapping error too, and none of the text comes with it. */
func TestErrorTellsTheCauseThroughWrapping(t *testing.T) {
	const held = "zq-held-value"
	get := func(err error) error { return &url.Error{Op: "Get", URL: held, Err: err} }
	for _, c := range []struct {
		want string
		err  error
	}{
		{"decrypt", crypto.ErrDecrypt},
		{"no-rows", pgx.ErrNoRows},
		{"db-closed", puddle.ErrClosedPool},
		{"db-closed", pgconn.ErrConnClosed},
		{"db-closed", pgx.ErrTxClosed},
		{"eof", get(io.EOF)},
		{"eof", io.ErrUnexpectedEOF},
		{"dns", get(&net.OpError{Op: "dial", Err: &net.DNSError{Err: held, Name: held, IsNotFound: true}})},
		{"tls", get(&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}})},
		{"tls", get(tls.RecordHeaderError{Msg: held})},
		{"tls", get(&net.OpError{Op: "remote error", Err: errors.New(held)})},
		{"tls", x509.HostnameError{Certificate: &x509.Certificate{}, Host: held}},
		{"connect", get(&net.OpError{Op: "dial", Err: errors.New(held)})},
		{"http-503", &broker.APIError{Broker: "TOSS", Step: held, Kind: broker.FailUnavailable, Detail: held, Status: 503}},
		{"broker-unavailable", &broker.APIError{Broker: "TOSS", Step: held, Kind: broker.FailUnavailable, Detail: held}},
		{"broker-rate_limited", &broker.APIError{Broker: "TOSS", Step: held, Kind: broker.FailLimited, Detail: held}},
	} {
		for _, err := range []error{c.err, fmt.Errorf("%s: %w", held, c.err)} {
			if got := logsafe.Error(err); got != c.want {
				t.Errorf("Error(%T) = %s, want %s", c.err, got, c.want)
			}
		}
	}
	/* what crypto itself answers to a value that does not open */
	cipher, err := crypto.New(held)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cipher.Decrypt(held); logsafe.Error(err) != "decrypt" {
		t.Errorf("a failed Decrypt = %s", logsafe.Error(err))
	}
}
