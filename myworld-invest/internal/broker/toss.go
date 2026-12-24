package broker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// TossClient is TossInvestClient: token → exchange rate → account → holdings or closed orders.
// Toss splits every Price into krw (domestic sum) and usd (foreign sum) without converting, so
// the KRW totals are krw + usd × rate. profitLoss.rate is a fraction (0.1516 = 15.16%).
type TossClient struct {
	base     string
	paths    *Paths
	tokens   tokenCache
	refused  refusals
	accounts accountCache
}

func NewTossClient(baseURL string, paths *Paths) *TossClient {
	return &TossClient{base: baseURL, paths: paths}
}

func (c *TossClient) Code() string { return Toss }

// Forget drops the token and the account list cached for this pair of app key and secret.
func (c *TossClient) Forget(appKey, appSecret string) {
	id := pairOf(appKey, appSecret)
	c.tokens.forget(id)
	c.accounts.forget(id)
}

var tossJSON = []string{"Content-Type", "application/json"}

func bearer(token string) []string { return []string{"Authorization", "Bearer " + token} }

func headers(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// token is POST TOKEN with the client credentials as a form. A cached token is reused until 60
// seconds before it expires (at least 30 seconds after it was issued). A failure is an APIError.
// After Toss refuses the credentials (AUTH), the same key and secret get that failure back for
// tossRefusalPause without another call: the dashboard asks every few seconds, and asking Toss
// each time fills the log and risks a lockout. A changed secret is asked right away.
func (c *TossClient) token(ctx context.Context, appKey, appSecret string) (string, error) {
	id := pairOf(appKey, appSecret)
	return c.tokens.obtain(id, func() (string, time.Time, error) {
		if e := c.refused.get(id); e != nil {
			return "", time.Time{}, e
		}
		token, expiresAt, err := c.issue(ctx, appKey, appSecret)
		var api *APIError
		if errors.As(err, &api) && api.Kind == FailAuth {
			c.refused.put(id, api)
			slog.WarnContext(ctx, "[TossInvestClient] 토큰 발급 거절, 같은 키로는 잠시 다시 시도하지 않음",
				"pauseSeconds", int(tossRefusalPause.Seconds()))
		}
		return token, expiresAt, err
	})
}

// tossRefusalPause is how long a refused key and secret are not sent to Toss again.
const tossRefusalPause = 60 * time.Second

// refusals remembers the token failures of refused credentials until their pause ends.
type refusals struct {
	mu  sync.Mutex
	m   map[pairID]refusal
	now func() time.Time
}

type refusal struct {
	err   *APIError
	until time.Time
}

func (r *refusals) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

func (r *refusals) get(id pairID) *APIError {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, ok := r.m[id]
	if !ok {
		return nil
	}
	if !r.clock().Before(f.until) {
		delete(r.m, id)
		return nil
	}
	return f.err
}

func (r *refusals) put(id pairID, err *APIError) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock()
	for k, f := range r.m {
		if !now.Before(f.until) {
			delete(r.m, k)
		}
	}
	if r.m == nil {
		r.m = map[pairID]refusal{}
	}
	r.m[id] = refusal{err: err, until: now.Add(tossRefusalPause)}
}

// Token is the access token the realtime quote connection opens with: the same cached token the
// REST calls use, issued when there is none.
func (c *TossClient) Token(ctx context.Context, appKey, appSecret string) (string, error) {
	return c.token(ctx, appKey, appSecret)
}

// DropToken forgets token after Toss refused it, so the next Token issues a new one.
func (c *TossClient) DropToken(appKey, appSecret, token string) {
	c.tokens.invalidate(pairOf(appKey, appSecret), token)
}

func (c *TossClient) issue(ctx context.Context, appKey, appSecret string) (string, time.Time, error) {
	path, err := c.path("TOKEN")
	if err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	form := "grant_type=client_credentials&client_id=" + formEncode(appKey) + "&client_secret=" + formEncode(appSecret)
	resp, err := callMap(ctx, post, c.base+path, []byte(form), "Content-Type", "application/x-www-form-urlencoded")
	if err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	token, _ := resp["access_token"].(string)
	if token == "" {
		return "", time.Time{}, c.fail(ctx, stepIssue, apiError(Toss, stepIssue, FailAuth, "access_token 없음"))
	}
	expiresIn := int64(1800)
	if exp := resp["expires_in"]; exp != nil {
		if n, err := strconv.ParseInt(jv.ToString(exp), 10, 64); err == nil {
			expiresIn = n
		}
	}
	life := expiresIn - 60
	if life < 30 {
		life = 30
	}
	slog.InfoContext(ctx, "[TossInvestClient] 토큰 발급 완료", "expiresIn", expiresIn)
	return token, time.Now().Add(time.Duration(life) * time.Second), nil
}

// tossWithToken runs a call that uses this key's token, once more with a fresh token if Toss rejects it.
func tossWithToken[T any](ctx context.Context, c *TossClient, appKey, appSecret string, call func(token string) (T, error)) (T, error) {
	return withToken(ctx, &c.tokens, pairOf(appKey, appSecret), "[TossInvestClient]",
		func() (string, error) { return c.token(ctx, appKey, appSecret) }, call)
}

func (c *TossClient) path(apiType string) (string, error) {
	p, err := c.paths.Path(Toss, apiType)
	if err != nil {
		return "", fmt.Errorf("%w: %s", errNoPath, apiType)
	}
	return p, nil
}

// fail classifies and logs a failed step. Only the kind and the status reach the log.
func (c *TossClient) fail(ctx context.Context, step string, err error) *APIError {
	e := classify(Toss, step, err)
	slog.ErrorContext(ctx, "[TossInvestClient] 증권사 호출 실패", append([]any{"step", step}, failAttrs(e, err)...)...)
	return e
}

// formEncode is how Spring's FormHttpMessageConverter writes a form value (URLEncoder rules).
func formEncode(s string) string { return jv.URLEncode(s) }

// exchangeRate is USD→KRW (result.rate). Failures give ZERO, which turns conversion off.
func (c *TossClient) exchangeRate(ctx context.Context, token string) jv.Decimal {
	rate, err := func() (jv.Decimal, error) {
		path, err := c.path("EXCHANGE_RATE")
		if err != nil {
			return jv.Zero(), err
		}
		url := c.base + jv.PathTemplate(path) + "?" + jv.Query("baseCurrency", USD, "quoteCurrency", KRW)
		resp, err := callMap(ctx, get, url, nil, headers(tossJSON, bearer(token))...)
		if err != nil || resp == nil {
			return jv.Zero(), err
		}
		result, err := object(resp["result"])
		if err != nil || result == nil {
			return jv.Zero(), err
		}
		return jv.ToDecimal(result["rate"]), nil
	}()
	if err != nil {
		e := classify(Toss, stepExchangeRate, err)
		slog.ErrorContext(ctx, "[TossInvestClient] 환율 조회 실패", failAttrs(e, err)...)
		return jv.Zero()
	}
	slog.Info("[TossInvestClient] 환율 조회 성공", "usdKrw", rate.String())
	return rate
}

// tossAcct is one account of GET ACCOUNTS: its accountSeq (an integer, the value of the
// X-Tossinvest-Account header), its accountType, and the last four characters of its number.
// The full account number is not kept.
type tossAcct struct {
	seq, kind, tail string
}

// tossAccountsTTL is how long the account list of one key is reused.
const tossAccountsTTL = 10 * time.Minute

// accountCache keeps the account list per registered pair of app key and secret.
type accountCache struct {
	mu  sync.Mutex
	m   map[pairID]cachedAccounts
	now func() time.Time
}

type cachedAccounts struct {
	list  []tossAcct
	until time.Time
}

func (a *accountCache) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *accountCache) get(id pairID) ([]tossAcct, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.m[id]
	if !ok || !a.clock().Before(c.until) {
		return nil, false
	}
	return c.list, true
}

func (a *accountCache) put(id pairID, list []tossAcct) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.clock()
	for k, c := range a.m {
		if !now.Before(c.until) {
			delete(a.m, k)
		}
	}
	if a.m == nil {
		a.m = map[pairID]cachedAccounts{}
	}
	a.m[id] = cachedAccounts{list: list, until: now.Add(tossAccountsTTL)}
}

func (a *accountCache) forget(id pairID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.m, id)
}

// accountList is the key's accounts, from the cache or from GET ACCOUNTS. fresh says Toss was
// asked just now. No account with an accountSeq is a FailAccount error, which is not cached.
func (c *TossClient) accountList(ctx context.Context, token string, id pairID) (list []tossAcct, fresh bool, err error) {
	if list, ok := c.accounts.get(id); ok {
		return list, false, nil
	}
	path, err := c.path("ACCOUNTS")
	if err != nil {
		return nil, false, c.fail(ctx, stepAccounts, err)
	}
	resp, err := callMap(ctx, get, c.base+jv.PathTemplate(path), nil, headers(tossJSON, bearer(token))...)
	if err != nil {
		return nil, false, c.fail(ctx, stepAccounts, err)
	}
	accounts, err := array(resp["result"])
	if err != nil {
		return nil, false, c.fail(ctx, stepAccounts, err)
	}
	if len(accounts) == 0 {
		return nil, false, c.fail(ctx, stepAccounts, apiError(Toss, stepAccounts, FailAccount, "계좌 없음"))
	}
	for _, x := range accounts {
		m, err := entry(x)
		if err != nil {
			return nil, false, c.fail(ctx, stepAccounts, err)
		}
		v := m["accountSeq"]
		if v == nil || jv.IsBlank(jv.ToString(v)) {
			continue
		}
		list = append(list, tossAcct{seq: jv.Trim(jv.ToString(v)), kind: jv.Text(m["accountType"]), tail: tail4(jv.Text(m["accountNo"]))})
	}
	if len(list) == 0 {
		return nil, false, c.fail(ctx, stepAccounts, apiError(Toss, stepAccounts, FailAccount, "accountSeq 없음"))
	}
	c.accounts.put(id, list)
	return list, true, nil
}

// tail4 is the last four characters of an account number longer than that, or "".
func tail4(no string) string {
	r := []rune(no)
	if len(r) <= 4 {
		return ""
	}
	return string(r[len(r)-4:])
}

// sameSeq reports that the stored account value is the integer accountSeq.
func sameSeq(stored, seq string) bool {
	a, errA := strconv.ParseInt(jv.Trim(stored), 10, 64)
	b, errB := strconv.ParseInt(seq, 10, 64)
	return errA == nil && errB == nil && a == b
}

// accountSeq picks the account of a key from what Toss lists, never from the stored value alone:
// the account whose accountSeq equals the stored value, or the first account when the stored
// value is blank or matches none (an old key may hold an account number there). Falling back is
// logged with its kind only, once per fetched list.
func (c *TossClient) accountSeq(ctx context.Context, token string, id pairID, stored *string) (string, error) {
	list, fresh, err := c.accountList(ctx, token, id)
	if err != nil {
		return "", err
	}
	kind := "blank"
	if !jv.BlankOrNil(stored) {
		for _, a := range list {
			if sameSeq(*stored, a.seq) {
				return a.seq, nil
			}
		}
		kind = "no-match"
	}
	if fresh {
		slog.InfoContext(ctx, "[TossInvestClient] 저장된 계좌 값으로 고르지 못해 첫 계좌 사용", "kind", kind, "accounts", len(list))
	}
	return list[0].seq, nil
}

var tossAccountNames = map[string]string{
	"BROKERAGE":            "종합매매",
	"OVERSEAS_DERIVATIVES": "해외파생",
	"PENSION_SAVINGS":      "연금저축",
	"RESHORING_INVESTMENT": "RIA",
}

// Accounts lists the key's accounts for the screen: accountSeq, a name for the account type
// ("계좌" for a type this code does not know) and the last four characters of the number.
func (c *TossClient) Accounts(ctx context.Context, appKey, appSecret string) ([]Account, error) {
	return tossWithToken(ctx, c, appKey, appSecret, func(token string) ([]Account, error) {
		list, _, err := c.accountList(ctx, token, pairOf(appKey, appSecret))
		if err != nil {
			return nil, err
		}
		out := make([]Account, 0, len(list))
		for _, a := range list {
			name := tossAccountNames[a.kind]
			if name == "" {
				name = "계좌"
			}
			out = append(out, Account{AccountSeq: a.seq, Name: name, Tail: a.tail})
		}
		return out, nil
	})
}

// FetchBalance fails on a token, account, or holdings failure. Only an answer that reads as a
// holdings overview gives a balance, so an account with no stocks is a real zero.
func (c *TossClient) FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error) {
	return tossWithToken(ctx, c, appKey, appSecret, func(token string) (Balance, error) {
		return c.balance(ctx, token, pairOf(appKey, appSecret), accountNo)
	})
}

func (c *TossClient) balance(ctx context.Context, token string, id pairID, accountNo *string) (Balance, error) {
	rate := c.exchangeRate(ctx, token)
	seq, err := c.accountSeq(ctx, token, id, accountNo)
	if err != nil {
		return Balance{}, err
	}
	path, err := c.path("HOLDINGS")
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	resp, err := callMap(ctx, get, c.base+jv.PathTemplate(path), nil,
		headers(tossJSON, bearer(token), []string{"X-Tossinvest-Account", seq})...)
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	if resp == nil || resp["result"] == nil {
		return Balance{}, c.fail(ctx, stepBalance, errShape)
	}
	b, err := ParseTossBalance(resp, rate)
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	return b, nil
}

// FetchTransactions stays lenient: a failure logs and gives no trades, so the balance that
// came back still shows on the dashboard.
func (c *TossClient) FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error) {
	txs, err := tossWithToken(ctx, c, appKey, appSecret, func(token string) ([]Transaction, error) {
		return c.transactions(ctx, token, pairOf(appKey, appSecret), accountNo)
	})
	if err != nil {
		return []Transaction{}, nil
	}
	return txs, nil
}

func (c *TossClient) transactions(ctx context.Context, token string, id pairID, accountNo *string) ([]Transaction, error) {
	seq, err := c.accountSeq(ctx, token, id, accountNo)
	if err != nil {
		return nil, err
	}
	txs, err := func() ([]Transaction, error) {
		now := today()
		path, err := c.path("ORDERS")
		if err != nil {
			return nil, err
		}
		url := c.base + jv.PathTemplate(path) + "?" + jv.Query("status", "CLOSED",
			"from", now.AddDate(0, 0, -30).Format(time.DateOnly), "to", now.Format(time.DateOnly), "limit", "100")
		resp, err := callMap(ctx, get, url, nil, headers(tossJSON, bearer(token), []string{"X-Tossinvest-Account", seq})...)
		if err != nil {
			return nil, err
		}
		return ParseTossTransactions(resp)
	}()
	if err != nil {
		return nil, c.fail(ctx, "거래내역 조회", err)
	}
	return txs, nil
}

// PlaceOrder only checks the token and account: the real order call was left commented out in
// Java, so a mock answer comes back. A failed check is a FAILED order with the screen text.
func (c *TossClient) PlaceOrder(ctx context.Context, appKey, appSecret string, accountNo, stockCode, orderType, _ *string,
	quantity int64, price *jv.Decimal) (OrderResult, error) {
	token, err := c.token(ctx, appKey, appSecret)
	if err != nil {
		return failedOrder(UserMessage(err)), nil
	}
	if _, err := c.accountSeq(ctx, token, pairOf(appKey, appSecret), accountNo); err != nil {
		return failedOrder(UserMessage(err)), nil
	}
	slog.InfoContext(ctx, "[TossInvestClient] 주문 API 호출 (모의)", "stockCode", strOr(stockCode), "orderType", strOr(orderType),
		"quantity", quantity, "price", decText(price))
	return mockOrder(Toss), nil
}

func decText(d *jv.Decimal) string {
	if d == nil {
		return "null"
	}
	return d.String()
}

// ParseTossBalance reads a HoldingsOverview answer. Exported for the parsing tests.
func ParseTossBalance(raw map[string]any, rate jv.Decimal) (Balance, error) {
	if raw == nil {
		return emptyBalance(), nil
	}
	result, err := object(raw["result"])
	if err != nil {
		return Balance{}, err
	}
	if result == nil {
		return emptyBalance(), nil
	}
	hasRate := rate.Sign() > 0
	hundred := jv.FromInt(100)

	totalKrwPurchase := nestedKrw(result, "totalPurchaseAmount")
	totalUsdPurchase := nestedUsd(result, "totalPurchaseAmount")
	marketValue, err := object(result["marketValue"])
	if err != nil {
		return Balance{}, err
	}
	totalKrwEval, totalUsdEval := jv.Zero(), jv.Zero()
	if marketValue != nil {
		totalKrwEval, totalUsdEval = nestedKrw(marketValue, "amount"), nestedUsd(marketValue, "amount")
	}
	pnl, err := object(result["profitLoss"])
	if err != nil {
		return Balance{}, err
	}
	totalKrwProfit, totalUsdProfit, overviewRate := jv.Zero(), jv.Zero(), jv.Zero()
	if pnl != nil {
		totalKrwProfit, totalUsdProfit = nestedKrw(pnl, "amount"), nestedUsd(pnl, "amount")
		overviewRate = jv.ToDecimal(pnl["rate"]).Mul(hundred)
	}

	trueTotal, truePurchase, trueProfit := totalKrwEval, totalKrwPurchase, totalKrwProfit
	if hasRate {
		trueTotal = totalKrwEval.Add(toKrw(totalUsdEval, rate))
		truePurchase = totalKrwPurchase.Add(toKrw(totalUsdPurchase, rate))
		trueProfit = totalKrwProfit.Add(toKrw(totalUsdProfit, rate))
	}

	items, err := array(result["items"])
	if err != nil {
		return Balance{}, err
	}
	positions := []Position{}
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchaseKrw := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()
	for _, x := range items {
		item, err := entry(x)
		if err != nil {
			return Balance{}, err
		}
		cur := jv.Text(item["currency"])
		if cur == "" {
			cur = USD
			if jv.Text(item["marketCountry"]) == "KR" {
				cur = KRW
			}
		}
		mv, err := object(item["marketValue"])
		if err != nil {
			return Balance{}, err
		}
		pl, err := object(item["profitLoss"])
		if err != nil {
			return Balance{}, err
		}
		evalAmt, purchaseAmt, profitRate, profitAmt := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()
		if mv != nil {
			evalAmt, purchaseAmt = jv.ToDecimal(mv["amount"]), jv.ToDecimal(mv["purchaseAmount"])
		}
		if pl != nil {
			profitRate, profitAmt = jv.ToDecimal(pl["rate"]).Mul(hundred), jv.ToDecimal(pl["amount"])
		}
		var evalKrw jv.Decimal
		if cur == USD {
			evalKrw = jv.Zero()
			purchaseKrw := jv.Zero()
			if hasRate {
				evalKrw, purchaseKrw = toKrw(evalAmt, rate), toKrw(purchaseAmt, rate)
			}
			forEvalUsd = forEvalUsd.Add(evalAmt)
			forEvalKrw = forEvalKrw.Add(evalKrw)
			forPurchaseKrw = forPurchaseKrw.Add(purchaseKrw)
		} else {
			evalKrw = evalAmt
			domEval = domEval.Add(evalAmt)
			domPurchase = domPurchase.Add(purchaseAmt)
		}
		positions = append(positions, Position{
			StockCode:           jv.Text(item["symbol"]),
			StockName:           str(jv.Text(item["name"])),
			Market:              str(jv.Text(item["marketCountry"])),
			Currency:            str(cur),
			Quantity:            jv.ToLong(item["quantity"]),
			AvgPrice:            dec(jv.ToDecimal(item["averagePurchasePrice"])),
			CurrentPrice:        dec(jv.ToDecimal(item["lastPrice"])),
			EvaluationAmount:    dec(evalAmt),
			EvaluationAmountKrw: dec(evalKrw),
			ProfitAmount:        dec(profitAmt),
			ProfitRate:          dec(profitRate),
		})
	}
	slog.Info("[TossInvestClient] 파싱 완료", "totalKrw", trueTotal.String(), "domesticKrw", domEval.String(),
		"foreignUsd", forEvalUsd.String(), "foreignKrw", forEvalKrw.String(), "rate", rate.String())
	return Balance{
		TotalEvaluationAmount: dec(trueTotal), TotalPurchaseAmount: dec(truePurchase), TotalProfitAmount: dec(trueProfit),
		TotalProfitRate: dec(overviewRate), DomesticEvaluationKrw: dec(domEval), DomesticPurchaseKrw: dec(domPurchase),
		ForeignEvaluationUsd: dec(forEvalUsd), ForeignEvaluationKrw: dec(forEvalKrw), ForeignPurchaseKrw: dec(forPurchaseKrw),
		UsdKrwRate: dec(rate), Positions: positions,
	}, nil
}

// ParseTossTransactions keeps the FILLED orders of an orders answer.
func ParseTossTransactions(raw map[string]any) ([]Transaction, error) {
	if raw == nil {
		return []Transaction{}, nil
	}
	result, err := object(raw["result"])
	if err != nil || result == nil {
		return []Transaction{}, err
	}
	orders, err := array(result["orders"])
	if err != nil || orders == nil {
		return []Transaction{}, err
	}
	out := []Transaction{}
	for _, x := range orders {
		o, err := entry(x)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(jv.Text(o["status"]), "FILLED") {
			continue
		}
		exec, err := object(o["execution"])
		if err != nil {
			return nil, err
		}
		cur := jv.Text(o["currency"])
		if cur == "" {
			cur = KRW
		}
		t := Transaction{
			TradeDate: orderedAt(jv.Text(o["orderedAt"])),
			StockCode: jv.Text(o["symbol"]),
			StockName: str(jv.Text(o["symbol"])),
			TradeType: jv.Text(o["side"]),
			Currency:  str(cur),
			Price:     jv.Zero().Ptr(), Amount: jv.Zero().Ptr(), Fee: jv.Zero().Ptr(),
		}
		if exec != nil {
			t.Quantity = jv.ToLong(exec["filledQuantity"])
			t.Price = dec(jv.ToDecimal(exec["averageFilledPrice"]))
			t.Amount = dec(jv.ToDecimal(exec["filledAmount"]))
			t.Fee = dec(jv.ToDecimal(exec["commission"]))
		}
		out = append(out, t)
	}
	return out, nil
}

// orderedAt takes the date of "yyyy-MM-ddTHH:mm:ss…"; anything else is today.
func orderedAt(s string) string {
	if jv.UTF16Len(s) < 19 {
		return today().Format(time.DateOnly)
	}
	t, err := time.Parse("2006-01-02T15:04:05", sub16(s, 0, 19))
	if err != nil {
		return today().Format(time.DateOnly)
	}
	return t.Format(time.DateOnly)
}

func nestedKrw(parent map[string]any, key string) jv.Decimal {
	child := parent[key]
	if m, ok := child.(map[string]any); ok {
		return jv.ToDecimal(m["krw"])
	}
	return jv.ToDecimal(child)
}

func nestedUsd(parent map[string]any, key string) jv.Decimal {
	if m, ok := parent[key].(map[string]any); ok {
		if m["usd"] == nil {
			return jv.Zero()
		}
		return jv.ToDecimal(m["usd"])
	}
	return jv.Zero()
}

// toKrw is usd × rate rounded HALF_UP to whole won.
func toKrw(usd, rate jv.Decimal) jv.Decimal {
	if usd.IsZero() {
		return jv.Zero()
	}
	return usd.Mul(rate).SetScale(0)
}

// Candle is one bar of a chart, in the order and units the chart response uses.
type Candle struct {
	Date     string
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Volume   int64
	Extended bool
}

var (
	seoul   = mustZone("Asia/Seoul")
	newYork = mustZone("America/New_York")
)

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

const stepCandles = "캔들 조회"

// FetchCandles is GET /api/v1/candles, newest first and at most 200 per page, followed through
// nextBefore up to targetCount (8 pages at most), then returned oldest first. A failed page keeps
// what was collected; the chart service falls back to Yahoo when nothing came.
func (c *TossClient) FetchCandles(ctx context.Context, appKey, appSecret, symbol, interval string, targetCount int,
	intraday bool, country string) []Candle {
	acc, err := tossWithToken(ctx, c, appKey, appSecret, func(token string) ([]Candle, error) {
		return c.candles(ctx, token, symbol, interval, targetCount, intraday, country)
	})
	if err != nil {
		slog.Warn("[TossInvestClient] 캔들 조회 실패", "symbol", symbol, "interval", interval, "err", err)
		return []Candle{}
	}
	slog.Info("[TossInvestClient] 캔들 조회 완료", "symbol", symbol, "interval", interval, "count", len(acc))
	return acc
}

// candles pages through the candles. A rejected token on the first page is an error, so the
// page loop can run again with a fresh token; any other failure keeps what was collected.
func (c *TossClient) candles(ctx context.Context, token, symbol, interval string, targetCount int, intraday bool,
	country string) ([]Candle, error) {
	zone := newYork
	if country == "KR" {
		zone = seoul
	}
	layout := time.DateOnly
	if intraday {
		layout = "2006-01-02 15:04"
	}
	acc := []Candle{}
	var before *string
	for guard := 0; len(acc) < targetCount && guard < 8; guard++ {
		want := targetCount - len(acc)
		if want > 200 {
			want = 200
		}
		q := []string{"symbol", symbol, "interval", interval, "count", strconv.Itoa(want), "adjusted", "true"}
		if before != nil {
			q = append(q, "before", *before)
		}
		resp, err := callMap(ctx, get, c.base+"/api/v1/candles?"+jv.Query(q...), nil, headers(tossJSON, bearer(token))...)
		if err != nil {
			e := classify(Toss, stepCandles, err)
			if len(acc) == 0 && rejected(e) {
				return nil, e
			}
			slog.WarnContext(ctx, "[TossInvestClient] 캔들 조회 실패",
				append([]any{"symbol", symbol, "interval", interval}, failAttrs(e, err)...)...)
			break
		}
		page, next, ok := tossCandles(resp, zone, layout)
		acc = append(acc, page...)
		if !ok || next == nil {
			break
		}
		before = next
	}
	for i, j := 0, len(acc)-1; i < j; i, j = i+1, j-1 {
		acc[i], acc[j] = acc[j], acc[i]
	}
	return acc, nil
}

// tossCandles reads one page. ok is false when the page ended the loop (no result or candles).
// A shape Java could not cast threw out of fetchCandles; here it ends the loop with what came.
func tossCandles(resp map[string]any, zone *time.Location, layout string) ([]Candle, *string, bool) {
	if resp == nil {
		return nil, nil, false
	}
	result, err := object(resp["result"])
	if err != nil || result == nil {
		return nil, nil, false
	}
	candles, err := array(result["candles"])
	if err != nil || len(candles) == 0 {
		return nil, nil, false
	}
	var out []Candle
	for _, x := range candles {
		m, err := entry(x)
		if err != nil {
			return out, nil, false
		}
		ts := jv.Text(m["timestamp"])
		date := ts
		if inst, ok := ParseTossInstant(ts); ok {
			date = inst.In(zone).Format(layout)
		} else if jv.UTF16Len(ts) >= 10 {
			date = sub16(ts, 0, 10)
		}
		out = append(out, Candle{
			Date: date, Open: toDouble(m["openPrice"]), High: toDouble(m["highPrice"]), Low: toDouble(m["lowPrice"]),
			Close: toDouble(m["closePrice"]), Volume: jv.Long(toDouble(m["volume"])),
		})
	}
	if nb := result["nextBefore"]; nb != nil {
		return out, str(jv.ToString(nb)), true
	}
	return out, nil, true
}

// ParseTossInstant tries an offset time, then a UTC instant, then a KST local time (the first
// 19 characters), as Toss formats times differently per API.
func ParseTossInstant(s string) (time.Time, bool) {
	if jv.IsBlank(s) {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02T15:04Z07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	head := s
	if jv.UTF16Len(s) > 19 {
		head = sub16(s, 0, 19)
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, head, seoul); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// toDouble is Double.parseDouble(val.toString()) with 0 for blanks and failures.
func toDouble(v any) float64 {
	if v == nil {
		return 0
	}
	s := jv.ToString(v)
	if jv.IsBlank(s) {
		return 0
	}
	f, err := strconv.ParseFloat(jv.Trim(s), 64)
	if err != nil && !(math.IsInf(f, 0)) {
		return 0
	}
	return f
}
