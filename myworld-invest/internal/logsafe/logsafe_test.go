package logsafe

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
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

func TestULIDKeepsOnlyAULID(t *testing.T) {
	id := ids.NewULID()
	if got := ULID(id); got != id {
		t.Errorf("ULID(%q) = %s", id, got)
	}
	for _, raw := range []string{"", "005930", "0101N0", "AAPL", "42", strings.ToLower(id), id[:25], id + "0",
		id[:25] + "U", "Z" + id[1:], strings.Repeat("zq-held-value ", 10)} {
		if got := ULID(raw); got != "other" {
			t.Errorf("ULID(%q) = %s", raw, got)
		}
	}
}
