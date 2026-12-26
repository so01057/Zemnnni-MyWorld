package broker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/crypto"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

/*
scriptedToss is a Toss made of a function: it records every call as "METHOD path?query" and

	answers a path with what the test set for it, or with a good default. Every value is made up.
*/
type scriptedToss struct {
	mu    sync.Mutex
	calls []string
	/* fail answers a path with this status until the test clears it */
	fail map[string]int
	/* retryAfter goes on a 429 */
	retryAfter string
	/* pages answers /api/v1/transactions by cursor ("" is the first page) */
	pages map[string]string
	/* accounts is the X-Tossinvest-Account of every transactions call */
	accounts []string
}

func newScriptedToss() *scriptedToss {
	return &scriptedToss{fail: map[string]int{}, pages: map[string]string{"": emptyTxPage}}
}

const emptyTxPage = `{"result":{"transactions":[],"nextCursor":null,"hasNext":false}}`

func (s *scriptedToss) client() *TossClient {
	c := NewTossClient("http://toss.test", tossPaths())
	c.send = s.send
	return c
}

func (s *scriptedToss) send(_ context.Context, method, rawURL string, _ []byte, headers ...string) (map[string]any, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	call := method + " " + u.Path
	if u.RawQuery != "" {
		call += "?" + u.RawQuery
	}
	s.calls = append(s.calls, call)
	if st := s.fail[u.Path]; st != 0 {
		return nil, &httpx.StatusError{Status: st, RetryAfter: s.retryAfter}
	}
	body := ""
	switch u.Path {
	case "/oauth2/token":
		body = `{"access_token":"made-up-token","expires_in":3600}`
	case "/api/v1/exchange-rate":
		body = `{"result":{"rate":"1400"}}`
	case "/api/v1/accounts":
		body = `{"result":[{"accountSeq":7},{"accountSeq":8}]}`
	case "/api/v1/holdings":
		body = `{"result":{"marketValue":{"amount":{"krw":"1000","usd":"0"}},"items":[]}}`
	case "/api/v1/transactions":
		for i := 0; i+1 < len(headers); i += 2 {
			if headers[i] == "X-Tossinvest-Account" {
				s.accounts = append(s.accounts, headers[i+1])
			}
		}
		page, ok := s.pages[u.Query().Get("cursor")]
		if !ok {
			return nil, &httpx.StatusError{Status: http.StatusBadRequest}
		}
		body = page
	default:
		return nil, &httpx.StatusError{Status: http.StatusNotFound}
	}
	/* read the way callMap reads an answer, so numbers come as they do from Toss */
	v, err := jv.Decode([]byte(body))
	if err != nil {
		return nil, err
	}
	return object(v)
}

/* count is how many recorded calls start with prefix */
func (s *scriptedToss) count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (s *scriptedToss) last() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) == 0 {
		return ""
	}
	return s.calls[len(s.calls)-1]
}

func parsed(t *testing.T, body string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

/* txLine is one made-up line of a transactions answer; fields overrides the defaults */
func txLine(typ, fields string) string {
	line := `{"transactionType":"` + typ + `","marketCountry":"KR","currency":"KRW","symbol":null,"assetClass":null,"isinCode":null,
		"quantity":null,"filledPrice":null,"amount":"100","commission":"0","tax":"0","netAmount":"100","exchangeRate":null,
		"settlementDate":"2026-12-01","settled":true,"transactionTime":"2026-12-01T10:00:00+09:00","isCancellation":false`
	if fields != "" {
		line += "," + fields
	}
	return line + "}"
}

func txAnswer(next string, lines ...string) string {
	cursor, more := "null", "false"
	if next != "" {
		cursor, more = `"`+next+`"`, "true"
	}
	return `{"result":{"transactions":[` + strings.Join(lines, ",") + `],"nextCursor":` + cursor + `,"hasNext":` + more + `}}`
}

func TestTossTransactionTypesBecomeOurs(t *testing.T) {
	want := map[string][3]string{
		"BUY":                     {TxBuy, FlowOut, "BUY"},
		"SELL":                    {TxSell, FlowIn, "SELL"},
		"DIVIDEND":                {TxDividend, FlowIn, ""},
		"INTEREST":                {TxInterest, FlowIn, ""},
		"DEPOSIT":                 {TxDeposit, FlowIn, ""},
		"WITHDRAWAL":              {TxWithdrawal, FlowOut, ""},
		"EXCHANGE_IN":             {TxExchange, FlowIn, ""},
		"EXCHANGE_OUT":            {TxExchange, FlowOut, ""},
		"FEE":                     {TxFee, FlowOut, ""},
		"SECURITIES_TRANSFER_IN":  {TxTransferIn, "", ""},
		"SECURITIES_TRANSFER_OUT": {TxTransferOut, "", ""},
		"SOMETHING_TOSS_ADDS":     {TxOther, "", ""},
	}
	for toss, w := range want {
		page, err := ParseTossTransactionPage(parsed(t, txAnswer("", txLine(toss, ""))))
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%s: %v %v", toss, page, err)
		}
		if got := page.Items[0]; got.Type != w[0] || got.Flow != w[1] || got.TradeType != w[2] {
			t.Errorf("%s = type %q flow %q tradeType %q, want %v", toss, got.Type, got.Flow, got.TradeType, w)
		}
	}
	if len(want) != len(tossTxTypes)+1 || len(tossTxOrder) != len(tossTxTypes) {
		t.Fatalf("the test covers %d Toss types, the client knows %d (%d in order)", len(want)-1, len(tossTxTypes), len(tossTxOrder))
	}
}

func TestTossTransactionFieldsAreRead(t *testing.T) {
	page, err := ParseTossTransactionPage(parsed(t, txAnswer("next-1",
		/* a trade not settled yet: no price, no processing time, an expected settlement day */
		txLine("BUY", `"symbol":"005930","assetClass":"STOCK","quantity":"3","amount":"210000","commission":"31.5","netAmount":"210031.5",
			"settlementDate":"2026-12-03","settled":false,"transactionTime":null`),
		/* a settled trade of a fraction of a share, processed after midnight KST */
		txLine("SELL", `"marketCountry":"US","currency":"USD","symbol":"AAPL","assetClass":"STOCK","quantity":"0.25","filledPrice":"200.4",
			"amount":"50.1","commission":"0.05","tax":"0.01","netAmount":"50.04","settlementDate":"2026-12-02",
			"transactionTime":"2026-12-01T16:30:00Z"`),
		/* a cancelled deposit keeps its type, and the money leaves */
		txLine("DEPOSIT", `"isCancellation":true`),
		/* a bond has no symbol */
		txLine("INTEREST", `"assetClass":"BOND","isinCode":"MADEUPISIN01"`),
		txLine("SECURITIES_TRANSFER_IN", `"symbol":"000660","quantity":"2","amount":null,"netAmount":null`),
	)))
	if err != nil || len(page.Items) != 5 || page.Next != "next-1" {
		t.Fatalf("page = %+v %v", page, err)
	}
	pending, sold, undone, bond, moved := page.Items[0], page.Items[1], page.Items[2], page.Items[3], page.Items[4]
	if !pending.Pending || pending.TradeDate != "2026-12-03" || pending.SettlementDate != "2026-12-03" || pending.Price != nil ||
		pending.Quantity != 3 || pd(pending.Amount) != "210000" || pd(pending.Fee) != "31.5" || pd(pending.NetAmount) != "210031.5" ||
		pending.StockCode != "005930" || pending.StockName != nil || ps(pending.Currency) != KRW {
		t.Errorf("pending = %+v", pending)
	}
	if sold.Pending || sold.TradeDate != "2026-12-02" || sold.SettlementDate != "2026-12-02" || sold.Quantity != 0 ||
		pd(sold.QuantityExact) != "0.25" || pd(sold.Price) != "200.4" || pd(sold.Tax) != "0.01" || ps(sold.Currency) != USD {
		t.Errorf("sold = %+v", sold)
	}
	if undone.Type != TxDeposit || undone.Flow != FlowOut || !undone.Cancelled || undone.StockCode != "" || undone.QuantityExact != nil {
		t.Errorf("cancelled deposit = %+v", undone)
	}
	if bond.StockCode != "MADEUPISIN01" || bond.Type != TxInterest {
		t.Errorf("bond = %+v", bond)
	}
	if moved.Amount != nil || moved.NetAmount != nil || moved.Quantity != 2 || moved.Flow != "" {
		t.Errorf("transfer = %+v", moved)
	}

	/* hasNext decides, not the cursor; and a broken answer is never an empty history */
	last, err := ParseTossTransactionPage(parsed(t, `{"result":{"transactions":[],"nextCursor":"left-over","hasNext":false}}`))
	if err != nil || last.Next != "" || last.Items == nil {
		t.Errorf("last page = %+v %v", last, err)
	}
	for _, broken := range []string{`{}`, `{"result":null}`, `{"result":{}}`, `{"result":{"transactions":{}}}`, `{"result":{"transactions":[null]}}`} {
		if _, err := ParseTossTransactionPage(parsed(t, broken)); err == nil {
			t.Errorf("%s read as a page", broken)
		}
	}
}

func TestTossTransactionPagesFollowTheCursorWithTheFilter(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		toss.pages[""] = txAnswer("cursor-2", txLine("DIVIDEND", ""), txLine("EXCHANGE_IN", ""))
		toss.pages["cursor-2"] = txAnswer("", txLine("EXCHANGE_OUT", ""))
		c := toss.client()
		ctx := context.Background()
		q := TxQuery{Types: []string{TxExchange, TxDividend}, From: "2026-11-01", To: "2026-12-31"}

		first, err := c.FetchTransactionPage(ctx, "ak", "as", nil, q)
		if err != nil || len(first.Items) != 2 || first.Next != "cursor-2" {
			t.Fatalf("first page = %+v %v", first, err)
		}
		if got, want := toss.last(), "GET /api/v1/transactions?limit=50&transactionTypes=EXCHANGE_IN,EXCHANGE_OUT,DIVIDEND&from=2026-11-01&to=2026-12-31"; got != want {
			t.Fatalf("first call\n got %s\nwant %s", got, want)
		}
		q.Cursor, q.Limit = first.Next, 500
		second, err := c.FetchTransactionPage(ctx, "ak", "as", nil, q)
		if err != nil || len(second.Items) != 1 || second.Next != "" {
			t.Fatalf("second page = %+v %v", second, err)
		}
		if got := toss.last(); !strings.HasSuffix(got, "&cursor=cursor-2") || !strings.Contains(got, "limit=100&") {
			t.Fatalf("second call = %s", got)
		}
		/* the account is the first of the key's list, read once */
		if toss.count("GET /api/v1/accounts") != 1 || strings.Join(toss.accounts, ",") != "7,7" {
			t.Fatalf("accounts calls %d, sent as %v", toss.count("GET /api/v1/accounts"), toss.accounts)
		}

		/* OTHER has no Toss name to filter by: nothing is sent */
		before := toss.count("GET /api/v1/transactions")
		_, err = c.FetchTransactionPage(ctx, "ak", "as", nil, TxQuery{Types: []string{TxOther}})
		if err == nil || toss.count("GET /api/v1/transactions") != before {
			t.Fatalf("OTHER filter: %v", err)
		}
		/* a cursor Toss does not take is a 400 the caller can tell */
		_, err = c.FetchTransactionPage(ctx, "ak", "as", nil, TxQuery{Cursor: "gone"})
		var api *APIError
		if !errors.As(err, &api) || api.Status != http.StatusBadRequest {
			t.Fatalf("bad cursor: %v", err)
		}
	})
}

func TestTossTransactionsAreReadOnceAMinutePerAccount(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		toss.pages[""] = txAnswer("more", txLine("BUY", `"symbol":"005930","quantity":"1"`))
		c := toss.client()
		ctx := context.Background()
		one, two := "7", "8"
		read := func(account *string) []Transaction {
			t.Helper()
			txs, err := c.FetchTransactions(ctx, "ak", "as", account)
			if err != nil || len(txs) != 1 {
				t.Fatalf("transactions = %v %v", txs, err)
			}
			return txs
		}
		calls := func() int { return toss.count("GET /api/v1/transactions") }

		for range 5 {
			read(&one)
			time.Sleep(10 * time.Second)
		}
		if calls() != 1 {
			t.Fatalf("%d calls in 50 seconds, want 1", calls())
		}
		/* only the first page, however much more there is, and only buys and sells */
		if toss.last() != "GET /api/v1/transactions?limit=50&transactionTypes=BUY,SELL" {
			t.Fatalf("call = %s", toss.last())
		}
		read(&two)
		if calls() != 2 || strings.Join(toss.accounts, ",") != "7,8" {
			t.Fatalf("another account: %d calls, accounts %v", calls(), toss.accounts)
		}
		time.Sleep(11 * time.Second)
		read(&one)
		if calls() != 3 {
			t.Fatalf("after a minute: %d calls, want 3", calls())
		}
		/* a deleted or changed key starts again */
		c.Forget("ak", "as")
		read(&one)
		if calls() != 4 {
			t.Fatalf("after Forget: %d calls, want 4", calls())
		}
		/* a failure after the minute gives the last answer, as one that is not new, and is not kept */
		time.Sleep(61 * time.Second)
		toss.fail["/api/v1/transactions"] = 500
		var old *TradesNotNew
		if txs, err := c.FetchTransactions(ctx, "ak", "as", &one); !errors.As(err, &old) || len(txs) == 0 || old.At.IsZero() {
			t.Fatalf("failed read = %v %v", txs, err)
		}
		toss.fail["/api/v1/transactions"] = 0
		read(&one)
		if calls() != 6 {
			t.Fatalf("after the failure: %d calls, want 6", calls())
		}
	})
}

func TestToss429IsSentAgainForGetOnly(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		c := toss.client()
		ctx := context.Background()
		id := pairOf("ak", "as")
		toss.fail["/api/v1/holdings"], toss.retryAfter = 429, "1"

		for _, method := range []string{post, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			before := len(toss.calls)
			_, err := c.call(ctx, id, groupAsset, method, "http://toss.test/api/v1/holdings", nil)
			var st *httpx.StatusError
			if !errors.As(err, &st) || st.Status != 429 || len(toss.calls) != before+1 {
				t.Fatalf("%s: %v, sent %d times, want once", method, err, len(toss.calls)-before)
			}
		}
		before := len(toss.calls)
		if _, err := c.call(ctx, id, groupAsset, get, "http://toss.test/api/v1/holdings", nil); err == nil || len(toss.calls) != before+2 {
			t.Fatalf("GET: %v, sent %d times, want twice", err, len(toss.calls)-before)
		}
	})
}

func TestTossRefusedDataCallsPauseTheKeyForAMinute(t *testing.T) {
	for _, tc := range []struct {
		status           int
		issues, holdings int
	}{
		/* 403 is not about the token: no new token, which would void the one in use */
		{http.StatusForbidden, 1, 1},
		/* 401 is: one new token and one more try */
		{http.StatusUnauthorized, 2, 2},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			buf := captureLog(t)
			synctest.Test(t, func(t *testing.T) {
				toss := newScriptedToss()
				c := toss.client()
				ctx := context.Background()
				acct := "7"
				toss.fail["/api/v1/holdings"] = tc.status
				counts := func() [2]int { return [2]int{toss.count("POST /oauth2/token"), toss.count("GET /api/v1/holdings")} }

				_, err := c.FetchBalance(ctx, "ak", "as", &acct)
				wantFail(t, err, FailAuth)
				if counts() != [2]int{tc.issues, tc.holdings} {
					t.Fatalf("first: issues and holdings calls = %v", counts())
				}
				sent := len(toss.calls)
				/* the balance of the pair gets the failure back, nothing is sent */
				for range 5 {
					_, err = c.FetchBalance(ctx, "ak", "as", &acct)
					wantFail(t, err, FailAuth)
					time.Sleep(10 * time.Second)
				}
				if len(toss.calls) != sent {
					t.Fatalf("during the pause %d more calls went out: %v", len(toss.calls)-sent, toss.calls[sent:])
				}
				/* the refusal was about the holdings: the transactions of the same pair still come */
				if txs, err := c.FetchTransactions(ctx, "ak", "as", &acct); err != nil || txs == nil {
					t.Fatalf("transactions during the pause: %v %v", txs, err)
				}
				if tc.status == http.StatusForbidden && UserMessage(err) != failMessages[failForbidden] {
					t.Fatalf("message = %q", UserMessage(err))
				}
				/* another pair of the same app key is not held back */
				if _, err := c.FetchTransactions(ctx, "ak", "other", &acct); err != nil {
					t.Fatalf("another pair: %v", err)
				}
				/* the token of the realtime connection is not part of the pause */
				if _, err := c.Token(ctx, "ak", "as"); err != nil {
					t.Fatalf("token during the pause: %v", err)
				}
				/* after the pause Toss is asked again, and a good answer ends it */
				time.Sleep(15 * time.Second)
				toss.fail["/api/v1/holdings"] = 0
				if _, err := c.FetchBalance(ctx, "ak", "as", &acct); err != nil {
					t.Fatalf("after the pause: %v", err)
				}
				lines := logLines(t, buf.String(), "데이터 호출 거절")
				if len(lines) != 1 || lines[0]["status"] != float64(tc.status) || lines[0]["step"] != stepBalance {
					t.Fatalf("pause lines = %v", lines)
				}
			})
		})
	}
}

func TestTossTokenFailuresThatAreNotAboutTheKey(t *testing.T) {
	t.Run("404 is a setup failure", func(t *testing.T) {
		captureLog(t)
		synctest.Test(t, func(t *testing.T) {
			toss := newScriptedToss()
			toss.fail["/oauth2/token"] = http.StatusNotFound
			c := toss.client()
			_, err := c.Token(context.Background(), "ak", "as")
			wantFail(t, err, FailConfig)
			if msg := UserMessage(err); msg != failMessages[FailConfig] || strings.Contains(msg, "키") {
				t.Fatalf("message = %q", msg)
			}
			/* asked once a minute, like a refused key */
			_, _ = c.Token(context.Background(), "ak", "as")
			if toss.count("POST /oauth2/token") != 1 {
				t.Fatalf("%d token calls, want 1", toss.count("POST /oauth2/token"))
			}
		})
	})
	t.Run("429 without Retry-After rests a minute", func(t *testing.T) {
		captureLog(t)
		synctest.Test(t, func(t *testing.T) {
			toss := newScriptedToss()
			toss.fail["/oauth2/token"] = http.StatusTooManyRequests
			c := toss.client()
			ctx := context.Background()
			acct := "7"
			_, err := c.FetchBalance(ctx, "ak", "as", &acct)
			wantFail(t, err, FailLimited)
			if msg := UserMessage(err); msg != failMessages[FailLimited] || strings.Contains(msg, "키") {
				t.Fatalf("message = %q", msg)
			}
			toss.fail["/oauth2/token"] = 0
			start := time.Now()
			for range 4 {
				time.Sleep(10 * time.Second)
				_, err = c.FetchBalance(ctx, "ak", "as", &acct)
				wantFail(t, err, FailLimited)
			}
			if toss.count("POST /oauth2/token") != 1 {
				t.Fatalf("%d token calls within the minute, want 1", toss.count("POST /oauth2/token"))
			}
			/* a call that comes close enough to the end of the rest waits for it */
			time.Sleep(10 * time.Second)
			_, err = c.FetchBalance(ctx, "ak", "as", &acct)
			if err != nil || toss.count("POST /oauth2/token") != 2 || time.Since(start) < 60*time.Second {
				t.Fatalf("after the minute: %v, %d token calls, at %s", err, toss.count("POST /oauth2/token"), time.Since(start))
			}
		})
	})
	if got := classify(KIS, stepIssue, &httpx.StatusError{Status: 429}).Kind; got != FailLimited {
		t.Fatalf("a 429 on another broker's token = %s", got)
	}
	if got := classify(Toss, stepBalance, &httpx.StatusError{Status: 404}).Kind; got != FailResponse {
		t.Fatalf("a 404 on a data call = %s", got)
	}
}

/* keyRows is a key store of several rows */
type keyRows []Key

func (r keyRows) ActiveKeys(_ context.Context, userID string) ([]Key, error) {
	var out []Key
	for _, k := range r {
		if k.UserID == userID && k.UseYn == "Y" {
			out = append(out, k)
		}
	}
	return out, nil
}
func (r keyRows) Find(_ context.Context, id string) (*Key, error) {
	for _, k := range r {
		if k.ID == id {
			return &k, nil
		}
	}
	return nil, nil
}
func (keyRows) Insert(context.Context, Key) error { return nil }
func (keyRows) Save(context.Context, Key) error   { return nil }

func TestDecryptedKeyIsOnlyTheUsersOwnActiveKey(t *testing.T) {
	cipher, err := crypto.New("test-cipher")
	if err != nil {
		t.Fatal(err)
	}
	row := func(id, user, use string) Key {
		return Key{ID: id, UserID: user, BrokerCode: Toss, AppKey: sealed(t, cipher, "ak-"+id), AppSecret: sealed(t, cipher, "as-"+id), UseYn: use}
	}
	old := row("k5", "u1", "Y")
	old.BrokerCode = KIS
	rows := keyRows{row("k1", "u1", "Y"), row("k2", "u2", "Y"), row("k3", "u1", "N"), old,
		{ID: "k4", UserID: "u1", BrokerCode: Toss, AppKey: "test not sealed", AppSecret: "test not sealed", UseYn: "Y"}}
	svc := NewKeyService(rows, cipher, NewClients())
	ctx := context.Background()
	if k, ok, err := svc.DecryptedKey(ctx, "u1", "k1"); err != nil || !ok || k.AppKey != "ak-k1" || k.AppSecret != "as-k1" {
		t.Fatalf("own key = %+v %v %v", k, ok, err)
	}
	for _, id := range []string{"k2", "k3", "k4", "k5", "none"} {
		if k, ok, err := svc.DecryptedKey(ctx, "u1", id); err != nil || ok || k.AppKey != "" || k.AppSecret != "" {
			t.Errorf("%s = %+v %v %v, want nothing", id, k, ok, err)
		}
	}
}

func TestLeavingUserDropsWhatTheClientsCached(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		cipher, err := crypto.New("test-cipher")
		if err != nil {
			t.Fatal(err)
		}
		toss := newScriptedToss()
		toss.pages[""] = txAnswer("", txLine("DEPOSIT", ""))
		c := toss.client()
		ctx := context.Background()
		for _, secret := range []string{"leaves", "stays"} {
			if _, err := c.FetchBalance(ctx, "ak", secret, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := c.FetchTransactions(ctx, "ak", secret, nil); err != nil {
				t.Fatal(err)
			}
			time.Sleep(2 * time.Second)
		}
		row := func(id, user, secret string) Key {
			return Key{ID: id, UserID: user, BrokerCode: Toss, AppKey: sealed(t, cipher, "ak"), AppSecret: sealed(t, cipher, secret), UseYn: "Y"}
		}
		svc := NewKeyService(keyRows{row("k1", "u1", "leaves"), row("k2", "u2", "stays")}, cipher, NewClients(c))
		held := func(secret string) [4]bool {
			id := pairOf("ak", secret)
			_, token := c.tokens.get(id)
			_, accounts := c.accounts.get(id)
			_, _, balance := c.balances.get(lastKey{id: id})
			_, _, trades := c.trades.get(lastKey{id: id})
			return [4]bool{token, accounts, balance, trades}
		}
		all := [4]bool{true, true, true, true}
		if held("leaves") != all || held("stays") != all {
			t.Fatalf("before: %v %v", held("leaves"), held("stays"))
		}
		forget, err := svc.Leaving(ctx, "u1")
		if err != nil {
			t.Fatal(err)
		}
		/* nothing goes until the rows are deleted and the caller says so */
		if held("leaves") != all {
			t.Fatalf("dropped too early: %v", held("leaves"))
		}
		forget()
		if held("leaves") != ([4]bool{}) || held("stays") != all {
			t.Fatalf("after: left %v, stayed %v", held("leaves"), held("stays"))
		}
	})
}

func TestTossTransactionTimeAndRateAreGivenAsTheyCame(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		/* the first two differ in time and rate only; the last two are the same in everything */
		same := txLine("DIVIDEND", "")
		toss.pages[""] = txAnswer("",
			txLine("BUY", `"currency":"USD","transactionTime":"2026-12-01T23:30:00+09:00","exchangeRate":"1400.10"`),
			txLine("BUY", `"currency":"USD","transactionTime":"2026-12-01T23:31:00+09:00","exchangeRate":"1401"`),
			txLine("BUY", `"settled":false,"transactionTime":null`),
			txLine("BUY", `"transactionTime":"2026-12-01T10:00:00"`),
			txLine("BUY", `"transactionTime":"2026-12-01T01:00:00Z","isinCode":"KR0000000001"`), same, same)
		page, err := toss.client().FetchTransactionPage(context.Background(), "ak", "as", nil, TxQuery{})
		if err != nil || len(page.Items) != 7 {
			t.Fatalf("%d lines, %v: no line is dropped for being like another", len(page.Items), err)
		}
		a, b := page.Items[0], page.Items[1]
		if a.TransactionTime != "2026-12-01T23:30:00+09:00" || b.TransactionTime != "2026-12-01T23:31:00+09:00" ||
			a.ExchangeRate.String() != "1400.10" || b.ExchangeRate.String() != "1401" {
			t.Fatalf("time and rate: %+v %+v", a, b)
		}
		if u := page.Items[2]; u.TransactionTime != "" || u.ExchangeRate != nil || !u.Pending {
			t.Fatalf("unsettled = %+v", u)
		}
		if page.Items[3].TransactionTime != "2026-12-01T10:00:00+09:00" || page.Items[4].TransactionTime != "2026-12-01T01:00:00Z" ||
			page.Items[4].ISIN != "KR0000000001" {
			t.Fatalf("offsets: %q %q", page.Items[3].TransactionTime, page.Items[4].TransactionTime)
		}
	})
}

func TestTossCursorThatComesBackEndsTheList(t *testing.T) {
	log := captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		toss.pages["made-up-cursor"] = txAnswer("made-up-cursor", txLine("DIVIDEND", ""))
		page, err := toss.client().FetchTransactionPage(context.Background(), "ak", "as", nil, TxQuery{Cursor: "made-up-cursor"})
		if err != nil || len(page.Items) != 1 || page.Next != "" || !page.Stopped {
			t.Fatalf("%+v, %v", page, err)
		}
	})
	stopped := 0
	for _, line := range strings.Split(log.String(), "\n") {
		if strings.Contains(line, "거래내역 읽기를 멈춤") {
			stopped++
		}
		if strings.Contains(line, "made-up-cursor") {
			t.Errorf("the log carries the cursor: %s", line)
		}
	}
	if stopped != 1 {
		t.Fatalf("logged %d times that it stopped", stopped)
	}
}

func TestTossUsdKrwIsKeptAMinuteAndStandsInForTen(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		toss := newScriptedToss()
		c := toss.client()
		ctx := context.Background()
		want := func(calls int, fresh, known bool) {
			t.Helper()
			if rate, ok := c.UsdKrw(ctx, "ak", "as"); ok != fresh || ok && rate.String() != "1400" {
				t.Fatalf("new rate %s %v, want %v", rate, ok, fresh)
			}
			rate, ok := c.LastUsdKrw()
			if ok != known || ok && rate.String() != "1400" || toss.count("GET /api/v1/exchange-rate") != calls {
				t.Fatalf("%s %v after %d calls, want %v after %d", rate, ok, toss.count("GET /api/v1/exchange-rate"), known, calls)
			}
		}
		want(1, true, true)
		time.Sleep(59 * time.Second)
		want(1, true, true)
		time.Sleep(2 * time.Second)
		toss.fail["/api/v1/exchange-rate"] = 500
		want(2, false, true)
		time.Sleep(10 * time.Minute)
		want(3, false, false)
	})
}

func TestTossAccountRefNamesTheAccountNotTheKey(t *testing.T) {
	captureLog(t)
	synctest.Test(t, func(t *testing.T) {
		c := newScriptedToss().client()
		ctx := context.Background()
		seq, first, err := c.AccountRef(ctx, "ak", "as", nil)
		if err != nil || seq != "7" || len(first) != 64 {
			t.Fatalf("%q %q %v", seq, first, err)
		}
		if _, again, _ := c.AccountRef(ctx, "other", "key", text("7")); again != first {
			t.Error("the same account by another key has another ref")
		}
		if seq, other, _ := c.AccountRef(ctx, "ak", "as", text("8")); seq != "8" || other == first {
			t.Errorf("account 8: %q, same ref %v", seq, other == first)
		}
	})
}
