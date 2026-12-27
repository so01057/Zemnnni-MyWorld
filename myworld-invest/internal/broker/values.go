package broker

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// errShape stands for the ClassCastException or NullPointerException Java hit when an answer
// did not have the expected shape. Each client caught it and fell back to an empty result.
var errShape = errors.New("[broker] unexpected response shape")

// object is a (Map) cast: null stays null, anything but an object is errShape.
func object(v any) (map[string]any, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errShape
	}
	return m, nil
}

// array is a (List) cast.
func array(v any) ([]any, error) {
	if v == nil {
		return nil, nil
	}
	a, ok := v.([]any)
	if !ok {
		return nil, errShape
	}
	return a, nil
}

// entry is one list element used as a Map: a null element threw on get().
func entry(v any) (map[string]any, error) {
	m, err := object(v)
	if err == nil && m == nil {
		return nil, errShape
	}
	return m, err
}

// callMap sends a request and reads the answer as bodyToMono(Map.class): an empty body is a
// null map, anything but a JSON object or null fails. Every broker call names this service and
// asks for JSON; the caller's headers come after, so they win. It goes out through httpx.Broker,
// which follows no redirect.
func callMap(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error) {
	raw, err := httpx.BrokerCall(ctx, method, url, body,
		append([]string{"User-Agent", httpx.UserAgent, "Accept", "application/json"}, headers...)...)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(raw)) == "" {
		return nil, nil
	}
	v, err := jv.Decode(raw)
	if err != nil {
		return nil, err
	}
	return object(v)
}

// jsonBody marshals a request body Java sent with Map.of.
func jsonBody(m map[string]string) []byte {
	b, _ := json.Marshal(m)
	return b
}

const (
	get  = http.MethodGet
	post = http.MethodPost
)

// sub16 is String.substring on UTF-16 indexes.
func sub16(s string, from, to int) string {
	u := utf16.Encode([]rune(s))
	return string(utf16.Decode(u[from:to]))
}

// splitAccount is KIS's "8 digits + 2 digit product code" split.
func splitAccount(accountNo string) (string, string) {
	if jv.UTF16Len(accountNo) >= 10 {
		return sub16(accountNo, 0, 8), sub16(accountNo, 8, 10)
	}
	return accountNo, "01"
}

// pairID names one registered pair of app key and secret: sha256(appKey NUL appSecret). Caches
// are keyed by it, so neither value is kept as a map key.
type pairID [sha256.Size]byte

func pairOf(appKey, appSecret string) pairID {
	return sha256.Sum256([]byte(appKey + "\x00" + appSecret))
}

// tokenCache keeps one token per registered pair of app key and secret: a token is given only to
// a request that carries the pair it was issued for. One issue runs per pair at a time, and
// concurrent requests with an empty cache share it. A token the broker rejects is dropped
// with invalidate, and forget drops a pair that was changed or deleted. minReissue is the
// shortest gap between two issues for one pair (KIS allows one a minute); a token asked for
// sooner is errReissueTooSoon.
type tokenCache struct {
	mu         sync.Mutex
	m          map[pairID]cachedToken
	issuing    map[pairID]*tokenIssue
	issuedAt   map[pairID]time.Time
	minReissue time.Duration
}

// tokenIssue is one issue under way and the requests waiting for it. token and err are set
// before done closes. cancel ends the call once nobody waits any more.
type tokenIssue struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiting int
	token   string
	err     error
}

type cachedToken struct {
	value     string
	expiresAt time.Time
}

// errReissueTooSoon is a new token asked for before minReissue passed since the last one.
var errReissueTooSoon = errors.New("토큰 재발급 최소 간격 전")

func (c *tokenCache) get(id pairID) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.m[id]
	if !ok || !time.Now().Before(t.expiresAt) {
		return "", false
	}
	return t.value, true
}

func (c *tokenCache) put(id pairID, value string, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[pairID]cachedToken{}
	}
	c.m[id] = cachedToken{value: value, expiresAt: expiresAt}
}

// invalidate drops the cached token only while it is still token, so a request that saw an old
// token does not drop the new one another request just got.
func (c *tokenCache) invalidate(id pairID, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.m[id]; ok && t.value == token {
		delete(c.m, id)
	}
}

// forget drops the pair's token. The time of its last issue stays, so minReissue still holds.
func (c *tokenCache) forget(id pairID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, id)
}

// obtain answers the pair's cached token, or calls issue once for all requests waiting on this
// pair; they all get its token or its error. issue returns the token and when the cache should
// stop using it. A request whose ctx ends stops waiting with ctx's error, and the issue goes on
// for the others: the context issue gets carries the values of the first request but not its
// deadline, and is canceled only when no request waits any more.
func (c *tokenCache) obtain(ctx context.Context, id pairID, issue func(ctx context.Context) (string, time.Time, error)) (string, error) {
	if t, ok := c.get(id); ok {
		return t, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	c.mu.Lock()
	/* an issue that ended since the look above left its token here */
	if t, ok := c.m[id]; ok && time.Now().Before(t.expiresAt) {
		c.mu.Unlock()
		return t.value, nil
	}
	f := c.issuing[id]
	if f == nil {
		if last := c.issuedAt[id]; c.minReissue > 0 && !last.IsZero() && time.Since(last) < c.minReissue {
			c.mu.Unlock()
			return "", errReissueTooSoon
		}
		ictx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		f = &tokenIssue{done: make(chan struct{}), cancel: cancel}
		if c.issuing == nil {
			c.issuing = map[pairID]*tokenIssue{}
		}
		c.issuing[id] = f
		go c.run(ictx, id, f, issue)
	}
	f.waiting++
	c.mu.Unlock()
	select {
	case <-f.done:
		return f.token, f.err
	case <-ctx.Done():
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	f.waiting--
	if f.waiting == 0 {
		f.cancel()
		if c.issuing[id] == f {
			delete(c.issuing, id)
		}
	}
	return "", ctx.Err()
}

// run makes the call of f and hands its result to everyone waiting. An issue nobody waited for
// to the end leaves nothing in the cache: a later one may have its token there already.
func (c *tokenCache) run(ctx context.Context, id pairID, f *tokenIssue, issue func(ctx context.Context) (string, time.Time, error)) {
	defer f.cancel()
	t, expiresAt, err := issue(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	f.token, f.err = t, err
	if c.issuing[id] == f {
		delete(c.issuing, id)
		if err == nil {
			if c.issuedAt == nil {
				c.issuedAt = map[pairID]time.Time{}
			}
			if c.m == nil {
				c.m = map[pairID]cachedToken{}
			}
			c.issuedAt[id] = time.Now()
			c.m[id] = cachedToken{value: t, expiresAt: expiresAt}
		}
	}
	close(f.done)
}

// waited turns the error of a request that stopped waiting for a token (its ctx ended) into an
// APIError like every other failure of the token step. Other errors pass as they are.
func waited(broker string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return classify(broker, stepIssue, err)
	}
	return err
}

// rejected is a call the broker refused for its token: an auth failure past the token step.
func rejected(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.Kind == FailAuth && api.Step != stepIssue
}

// withToken runs call with the cached token. When the broker rejects that token (someone else
// got a new one with the same pair, which voids the old one at Toss), the token is dropped and
// call runs once more with a fresh one. A second rejection is returned as it is.
func withToken[T any](ctx context.Context, cache *tokenCache, id pairID, logPrefix string,
	token func() (string, error), call func(token string) (T, error)) (T, error) {
	t, err := token()
	if err != nil {
		var zero T
		return zero, err
	}
	out, err := call(t)
	if !rejected(err) {
		return out, err
	}
	slog.WarnContext(ctx, logPrefix+" 토큰 거부, 다시 발급해 한 번 재시도")
	cache.invalidate(id, t)
	if t, err = token(); err != nil {
		var zero T
		return zero, err
	}
	return call(t)
}

// mockOrder is the answer every client gave while the real order call stayed commented out.
func mockOrder(broker string) OrderResult {
	return OrderResult{OrderID: str("MOCK-" + broker + "-" + millis()), Status: "MOCK", Message: "모의 주문 처리됨 (실제 거래 비활성)"}
}

func failedOrder(msg string) OrderResult { return OrderResult{Status: "FAILED", Message: msg} }

func millis() string { return strconv.FormatInt(time.Now().UnixMilli(), 10) }

// orderSide is the order type as a caller sent it, cut to "BUY", "SELL" or "other": the caller
// can write anything there.
func orderSide(p *string) string {
	if p != nil && (*p == "BUY" || *p == "SELL") {
		return *p
	}
	return "other"
}

func strOr(p *string) string {
	if p == nil {
		return "null"
	}
	return *p
}
