package broker

import (
	"context"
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
// asks for JSON; the caller's headers come after, so they win.
func callMap(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error) {
	raw, err := httpx.Call(ctx, method, url, body,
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

// tokenCache is the per-app-key token cache Toss and Kiwoom kept in a ConcurrentHashMap. Issuing
// is serialized per app key, so concurrent requests with an empty cache share one issue. A token
// the broker rejects is dropped with invalidate. minReissue is the shortest gap between two
// issues for one key (KIS allows one a minute); a token asked for sooner is errReissueTooSoon.
type tokenCache struct {
	mu         sync.Mutex
	m          map[string]cachedToken
	issuing    map[string]*sync.Mutex
	issuedAt   map[string]time.Time
	minReissue time.Duration
}

type cachedToken struct {
	value     string
	expiresAt time.Time
}

// errReissueTooSoon is a new token asked for before minReissue passed since the last one.
var errReissueTooSoon = errors.New("토큰 재발급 최소 간격 전")

func (c *tokenCache) get(appKey string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.m[appKey]
	if !ok || !time.Now().Before(t.expiresAt) {
		return "", false
	}
	return t.value, true
}

func (c *tokenCache) put(appKey, value string, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]cachedToken{}
	}
	c.m[appKey] = cachedToken{value: value, expiresAt: expiresAt}
}

// invalidate drops the cached token only while it is still token, so a request that saw an old
// token does not drop the new one another request just got.
func (c *tokenCache) invalidate(appKey, token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.m[appKey]; ok && t.value == token {
		delete(c.m, appKey)
	}
}

func (c *tokenCache) keyLock(appKey string) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.issuing == nil {
		c.issuing = map[string]*sync.Mutex{}
	}
	l, ok := c.issuing[appKey]
	if !ok {
		l = &sync.Mutex{}
		c.issuing[appKey] = l
	}
	return l
}

// obtain answers the cached token, or calls issue once for all requests waiting on this key.
// issue returns the token and when the cache should stop using it.
func (c *tokenCache) obtain(appKey string, issue func() (string, time.Time, error)) (string, error) {
	if t, ok := c.get(appKey); ok {
		return t, nil
	}
	l := c.keyLock(appKey)
	l.Lock()
	defer l.Unlock()
	if t, ok := c.get(appKey); ok {
		return t, nil
	}
	c.mu.Lock()
	last := c.issuedAt[appKey]
	c.mu.Unlock()
	if c.minReissue > 0 && !last.IsZero() && time.Since(last) < c.minReissue {
		return "", errReissueTooSoon
	}
	t, expiresAt, err := issue()
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	if c.issuedAt == nil {
		c.issuedAt = map[string]time.Time{}
	}
	c.issuedAt[appKey] = time.Now()
	c.mu.Unlock()
	c.put(appKey, t, expiresAt)
	return t, nil
}

// rejected is a call the broker refused for its token: an auth failure past the token step.
func rejected(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.Kind == FailAuth && api.Step != stepIssue
}

// withToken runs call with the cached token. When the broker rejects that token (someone else
// got a new one with the same key, which voids the old one at Toss), the token is dropped and
// call runs once more with a fresh one. A second rejection is returned as it is.
func withToken[T any](ctx context.Context, cache *tokenCache, appKey, logPrefix string,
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
	cache.invalidate(appKey, t)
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

func strOr(p *string) string {
	if p == nil {
		return "null"
	}
	return *p
}
