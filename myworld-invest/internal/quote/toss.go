package quote

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/platform"
)

// The Toss realtime protocol, from its AsyncAPI document (see the service doc): the handshake
// carries the REST access token and the User-Agent of the REST calls, the client declares its
// whole subscription as one JSON array,
// trades come as {"type":"message","topic":"trade:kr:005930","data":{...}}, and the client keeps
// the connection alive with the bare text PING.
const (
	tossTrade = "trade"
	// tossReadLimit is the largest frame taken. A trade is a few hundred bytes, and the answer to a
	// declaration names MaxStocks stocks at most, a few kilobytes. A larger frame ends the
	// connection, and the hub makes a new one.
	tossReadLimit = 64 << 10
)

// Why a Toss connection could not be made or ended.
const (
	kindToken        = "token"
	kindUnauthorized = "unauthorized"
	kindForbidden    = "forbidden"
	kindDial         = "dial"
	kindInsecureURL  = "insecure-url"
	kindServerError  = "server-error"
)

// tossErrors are the error codes Toss documents; they are logged as the kind of the failure.
// Any other code is logged as kindServerError.
var tossErrors = map[string]bool{
	"wrong-format": true, "no-type": true, "invalid-type": true, "no-codes": true, "too-many-topics": true,
	"too-many": true, "rate-limit-exceeded": true, "internal-error": true, "auth-revoked": true, "server-shutdown": true,
}

// kst is Korea time, which has no daylight saving.
var kst = time.FixedZone("KST", 9*60*60)

// Tokens gives the Toss access token of a pair of app key and secret (broker.TossClient: the same cache the REST
// calls use) and forgets one Toss refused.
type Tokens interface {
	Token(ctx context.Context, appKey, appSecret string) (string, error)
	DropToken(appKey, appSecret, token string)
}

// TossFeed connects to the Toss realtime WebSocket.
type TossFeed struct {
	tokens Tokens
	url    string
}

func NewTossFeed(tokens Tokens, url string) *TossFeed { return &TossFeed{tokens: tokens, url: url} }

func (f *TossFeed) Broker() string { return broker.Toss }

// Connect dials with the cached token. When the handshake answers 401 the token is dropped and
// one new token is tried. A refused key, a second 401 and a 403 (address not allowed) hold the
// retry at the longest gap.
func (f *TossFeed) Connect(ctx context.Context, cred Credential) (Conn, error) {
	if !secure(f.url) {
		return nil, &Failure{Kind: kindInsecureURL, Hold: true}
	}
	ws, token, err := f.dial(ctx, cred)
	if kind := failure(err, "").Kind; err != nil && kind == kindUnauthorized {
		slog.WarnContext(ctx, "[TossQuoteFeed] 토큰 거부, 다시 발급해 한 번 재시도")
		f.tokens.DropToken(cred.AppKey, cred.AppSecret, token)
		if ws, token, err = f.dial(ctx, cred); err != nil && failure(err, "").Kind == kindUnauthorized {
			return nil, &Failure{Kind: kindUnauthorized, Hold: true}
		}
	}
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(tossReadLimit)
	return &tossConn{feed: f, ws: ws, cred: cred, token: token, rejected: map[string]bool{}}, nil
}

func (f *TossFeed) dial(ctx context.Context, cred Credential) (*websocket.Conn, string, error) {
	token, err := f.tokens.Token(ctx, cred.AppKey, cred.AppSecret)
	if err != nil {
		var api *broker.APIError
		return nil, "", &Failure{Kind: kindToken, Hold: errors.As(err, &api) && api.Kind == broker.FailAuth}
	}
	ws, resp, err := websocket.Dial(ctx, f.url, &websocket.DialOptions{
		HTTPClient: noRedirect,
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}, "User-Agent": {httpx.UserAgent}},
	})
	if err == nil {
		return ws, token, nil
	}
	status := 0
	if resp != nil {
		status = resp.StatusCode
	}
	switch status {
	case http.StatusUnauthorized:
		return nil, token, &Failure{Kind: kindUnauthorized}
	case http.StatusForbidden:
		return nil, token, &Failure{Kind: kindForbidden, Hold: true}
	}
	return nil, token, &Failure{Kind: kindDial}
}

// noRedirect makes the handshake request and follows no redirect: a redirect answer is a failed
// connection like any other, retried by the hub.
var noRedirect = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// secure reports a wss URL, or a ws one to this machine (a local fake), without user info: the
// same rule as TOSS_API_URL. The token never goes out in the clear.
func secure(raw string) bool { return platform.TokenURL(raw, "wss", "ws") }

type tossConn struct {
	feed  *TossFeed
	ws    *websocket.Conn
	cred  Credential
	token string

	mu sync.Mutex
	// rejected are the topics Toss refused on this connection. Declaring them again would be
	// refused again, so they are left out.
	rejected map[string]bool
}

func tossTopic(s Stock) string { return tossTrade + ":" + s.Market + ":" + s.Code }

// Declare sends the whole subscription: one entry a market, each with its codes. Nothing to
// follow is the empty array.
func (c *tossConn) Declare(ctx context.Context, stocks []Stock) error {
	type entry struct {
		Type  string   `json:"type"`
		Codes []string `json:"codes"`
	}
	list := []entry{}
	at := map[string]int{}
	c.mu.Lock()
	for _, s := range stocks {
		if c.rejected[tossTopic(s)] {
			continue
		}
		i, ok := at[s.Market]
		if !ok {
			i = len(list)
			at[s.Market] = i
			list = append(list, entry{Type: tossTrade + ":" + s.Market})
		}
		list[i].Codes = append(list[i].Codes, s.Code)
	}
	c.mu.Unlock()
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return c.ws.Write(ctx, websocket.MessageText, b)
}

func (c *tossConn) Ping(ctx context.Context) error {
	return c.ws.Write(ctx, websocket.MessageText, []byte("PING"))
}

func (c *tossConn) Recv(ctx context.Context) (Frame, error) {
	_, b, err := c.ws.Read(ctx)
	if err != nil {
		return Frame{}, err
	}
	v, err := jv.Decode(b)
	if err != nil {
		return Frame{}, nil
	}
	m, _ := v.(map[string]any)
	switch jv.Text(m["type"]) {
	case "message":
		if q, ok := tossTradeQuote(m); ok {
			return Frame{Quotes: []Quote{q}}, nil
		}
	case "subscriptions":
		list, _ := m["rejected"].([]any)
		c.mu.Lock()
		for _, x := range list {
			r, _ := x.(map[string]any)
			c.rejected[jv.Text(r["target"])] = true
		}
		c.mu.Unlock()
		return Frame{Rejected: len(list)}, nil
	case "error":
		e, _ := m["error"].(map[string]any)
		code := jv.Text(e["code"])
		if code == "auth-revoked" {
			c.feed.tokens.DropToken(c.cred.AppKey, c.cred.AppSecret, c.token)
		}
		if !tossErrors[code] {
			code = kindServerError
		}
		return Frame{}, &Failure{Kind: code}
	}
	return Frame{}, nil
}

// tossTradeQuote reads a trade frame. Its topic is trade:{market}:{symbol}; a frame of another
// channel, or one with no price, is not a quote.
func tossTradeQuote(m map[string]any) (Quote, bool) {
	parts := strings.SplitN(jv.Text(m["topic"]), ":", 3)
	if len(parts) != 3 || parts[0] != tossTrade || parts[2] == "" {
		return Quote{}, false
	}
	data, _ := m["data"].(map[string]any)
	price := jv.ToDecimal(data["price"])
	if price.Sign() <= 0 {
		return Quote{}, false
	}
	q := Quote{Market: parts[1], StockCode: parts[2], CurrentPrice: price, Currency: jv.Text(data["currency"])}
	if t, err := time.Parse(time.RFC3339Nano, jv.Text(data["timestamp"])); err == nil {
		q.Time = t.In(kst).Format(time.TimeOnly)
	}
	return q, true
}

func (c *tossConn) Close() error { return c.ws.Close(websocket.StatusNormalClosure, "") }
