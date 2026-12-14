package broker

import (
	"context"
	"encoding/json"
	"errors"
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
// null map, anything but a JSON object or null fails.
func callMap(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error) {
	raw, err := httpx.Call(ctx, method, url, body, headers...)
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

// tokenCache is the per-app-key token cache Toss and Kiwoom kept in a ConcurrentHashMap.
type tokenCache struct {
	mu sync.Mutex
	m  map[string]cachedToken
}

type cachedToken struct {
	value     string
	expiresAt time.Time
}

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
