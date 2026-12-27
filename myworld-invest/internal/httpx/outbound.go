package httpx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Outbound is the HTTP client for market data and Kakao calls. Java's WebClient had no
// response timeout; this one gives up after a minute so a stuck upstream cannot pin a request.
var Outbound = &http.Client{Timeout: 60 * time.Second}

// Broker is the HTTP client for calls to a broker (token issue and REST). It follows no
// redirect: a 3xx answer comes back as it is, and BrokerCall reports it as a StatusError like
// any other answer that is not 2xx.
var Broker = &http.Client{
	Timeout:       60 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// UserAgent names this service on broker calls. It never imitates a browser.
const UserAgent = "myworld-invest/1.0"

// FailBodyMax is how much of a non-2xx body is read. An error answer that says why is short; the
// rest of a longer one is dropped.
const FailBodyMax = 64 << 10

// StatusError is a non-2xx answer (WebClientResponseException in Java). Body is kept so a caller
// can read an error code out of it, cut at FailBodyMax; Error() carries it, so never log a
// StatusError as it is.
type StatusError struct {
	Status      int
	ContentType string
	Body        string
	// RetryAfter is the Retry-After header as it came, "" when there was none.
	RetryAfter string
}

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.Status, e.Body) }

// HTTPStatus is the status of the answer, the one part of it that may be logged.
func (e *StatusError) HTTPStatus() int { return e.Status }

// Call sends one request and returns the body of a 2xx answer. headers are set in order.
func Call(ctx context.Context, method, url string, body []byte, headers ...string) ([]byte, error) {
	return call(ctx, Outbound, method, url, body, headers)
}

// BrokerCall is Call for a request to a broker: it goes out through Broker.
func BrokerCall(ctx context.Context, method, url string, body []byte, headers ...string) ([]byte, error) {
	return call(ctx, Broker, method, url, body, headers)
}

func call(ctx context.Context, client *http.Client, method, url string, body []byte, headers []string) ([]byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return nil, err
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	failed := resp.StatusCode < 200 || resp.StatusCode > 299
	limit := int64(32 << 20)
	if failed {
		limit = FailBodyMax
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, err
	}
	if failed {
		return nil, &StatusError{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: string(raw),
			RetryAfter: resp.Header.Get("Retry-After")}
	}
	return raw, nil
}
