package logsafe

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"net/url"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type status struct{ error }

func (status) HTTPStatus() int { return 503 }

func TestErrorNamesTheKindAndNothingOfTheText(t *testing.T) {
	const held = "zq-held-value"
	for want, err := range map[string]error{
		"http-503":            fmt.Errorf("%s: %w", held, status{errors.New(held)}),
		"db-22021":            &pgconn.PgError{Code: "22021", Message: held},
		"smtp-550":            &textproto.Error{Code: 550, Msg: held},
		"canceled":            &url.Error{Op: "Get", URL: held, Err: context.Canceled},
		"timeout":             &url.Error{Op: "Get", URL: held, Err: context.DeadlineExceeded},
		"connect":             &url.Error{Op: "Get", URL: held, Err: errors.New(held)},
		"*errors.errorString": fmt.Errorf("%s: %w", held, errors.New(held)),
	} {
		if got := Error(err); got != want {
			t.Errorf("Error(%v) = %s, want %s", err, got, want)
		}
	}
}

func TestCountryKeepsOnlyTheKnownOnes(t *testing.T) {
	kr, other := "KR", "zq-held-value"
	for want, p := range map[string]*string{"KR": &kr, "other": &other} {
		if got := Country(p); got != want {
			t.Errorf("Country = %s, want %s", got, want)
		}
	}
	if got := Country(nil); got != "other" {
		t.Errorf("Country(nil) = %s", got)
	}
}

func TestNumberKeepsOnlyDigits(t *testing.T) {
	for want, raw := range map[string]string{"42": "42", "other": "zq-held-value"} {
		if got := Number(raw); got != want {
			t.Errorf("Number = %s, want %s", got, want)
		}
	}
	for _, raw := range []string{"", "12a", "-1", "1 2", "123456789012345678901"} {
		if got := Number(raw); got != "other" {
			t.Errorf("Number(%q) = %s", raw, got)
		}
	}
}
