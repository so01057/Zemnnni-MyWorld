package broker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// TossClient is TossInvestClient: token → exchange rate → account → holdings or transactions.
// Toss splits every Price into krw (domestic sum) and usd (foreign sum) without converting, so
// the KRW totals are krw + usd × rate. profitLoss.rate is a fraction (0.1516 = 15.16%).
type TossClient struct {
	base    string
	paths   *Paths
	tokens  tokenCache
	refused refusals
	// denied is the data calls Toss refuses for a pair whose token it issues, by pair and kind
	// of call (see tossWithToken and deniedOf).
	denied refusals
	// limits spaces the calls of each key and rate limit group, and rests a group after a 429.
	limits tossLimits
	// accounts is the account list of each key, kept for tossAccountsFor.
	accounts accountCache
	// balances and trades are the last answers, shown while the calls of a key are limited or not
	// answered (see standsIn).
	// trades is also the answer FetchTransactions reuses for tossTradesFor.
	balances lastGood[Balance]
	trades   lastGood[[]Transaction]
	// rates is the exchange rate every key shares (see currentRate).
	rates keptRate
	// send is callMap when nil.
	send sender
}

func NewTossClient(baseURL string, paths *Paths) *TossClient {
	return &TossClient{base: baseURL, paths: paths}
}

func (c *TossClient) Code() string { return Toss }

// Forget drops what is cached for this pair of app key and secret: the token, the account list
// and the last answers.
func (c *TossClient) Forget(appKey, appSecret string) {
	id := pairOf(appKey, appSecret)
	c.tokens.forget(id)
	c.accounts.forget(id)
	c.balances.forget(id)
	c.trades.forget(id)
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
// After Toss refuses the credentials (AUTH) or does not serve the token path (CONFIG), the same
// key and secret get that failure back for tossRefusalPause without another call: the dashboard
// asks every few seconds, and asking Toss each time fills the log and risks a lockout. A changed
// secret is asked right away. A 429 is neither: the token group rests instead (see tossLimits).
func (c *TossClient) token(ctx context.Context, appKey, appSecret string) (string, error) {
	id := pairOf(appKey, appSecret)
	t, err := c.tokens.obtain(ctx, id, func(ctx context.Context) (string, time.Time, error) {
		if e := c.refused.get(id); e != nil {
			return "", time.Time{}, e
		}
		token, expiresAt, err := c.issue(ctx, appKey, appSecret)
		var api *APIError
		if errors.As(err, &api) && (api.Kind == FailAuth || api.Kind == FailConfig) {
			c.refused.put(id, api)
			slog.WarnContext(ctx, "[TossInvestClient] 토큰 발급 거절, 같은 키로는 잠시 다시 시도하지 않음",
				"kind", api.Kind, "pauseSeconds", int(tossRefusalPause.Seconds()))
		}
		return token, expiresAt, err
	})
	return t, waited(Toss, err)
}

// tossRefusedKey reports a token answer that says the app key and secret are wrong: HTTP 401
// with the error invalid_client, which is the one answer the OpenAPI document (1.2.32, POST
// /oauth2/token) gives for a wrong client_id or client_secret or a client that is turned off. A
// 400 is about the shape of the request and a 403 about the caller's IP.
func tossRefusedKey(err error) bool {
	var st *httpx.StatusError
	return errors.As(err, &st) && st.Status == http.StatusUnauthorized && errorCode(st.Body) == "invalid_client"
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
	resp, err := c.call(ctx, pairOf(appKey, appSecret), groupAuth, post, c.base+path, []byte(form),
		"Content-Type", "application/x-www-form-urlencoded")
	if err != nil {
		e := c.fail(ctx, stepIssue, err)
		e.KeyRefused = tossRefusedKey(err)
		return "", time.Time{}, e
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

// tossWithToken runs a data call with this pair's token. A 401 means the token is void (someone
// else got a new one with the same pair), so the call runs once more with a fresh token. A 403
// says nothing about the token (the caller's IP is not allowed, the key lacks the permission), so
// no new token is asked for: a new token would only void the one the realtime connection uses.
// A call that ends refused either way starts tossRefusalPause for this kind of call (op: the
// balance, the transactions, the candles, the account list of Accounts) with this pair: it gets the same failure back without
// a token issue or a call, until the pause ends. The pause is per kind of call because a 403 can
// be about one API only (a key without the permission for it); the others keep working. When
// Toss refuses the caller as a whole (an IP that is not allowed), each kind finds out on its own.
func tossWithToken[T any](ctx context.Context, c *TossClient, op, appKey, appSecret string, call func(token string) (T, error)) (T, error) {
	var zero T
	id := pairOf(appKey, appSecret)
	held := deniedOf(id, op)
	if e := c.denied.get(held); e != nil {
		return zero, e
	}
	token, err := c.token(ctx, appKey, appSecret)
	if err != nil {
		return zero, err
	}
	out, err := call(token)
	if rejected(err) && statusOf(err) != http.StatusForbidden {
		slog.WarnContext(ctx, "[TossInvestClient] 토큰 거부, 다시 발급해 한 번 재시도")
		c.tokens.invalidate(id, token)
		if token, err = c.token(ctx, appKey, appSecret); err != nil {
			return zero, err
		}
		out, err = call(token)
	}
	if rejected(err) {
		var api *APIError
		errors.As(err, &api)
		c.denied.put(held, api)
		slog.WarnContext(ctx, "[TossInvestClient] 데이터 호출 거절, 같은 키로는 잠시 다시 시도하지 않음",
			"step", op, "status", api.Status, "pauseSeconds", int(tossRefusalPause.Seconds()))
		return zero, err
	}
	return out, err
}

// deniedOf names one kind of data call of one pair in TossClient.denied: sha256(pair NUL op).
func deniedOf(id pairID, op string) pairID {
	return sha256.Sum256(append(append(id[:], 0), op...))
}

// statusOf is the HTTP status of a broker failure, 0 when err is not one or had no answer.
func statusOf(err error) int {
	var api *APIError
	if errors.As(err, &api) {
		return api.Status
	}
	return 0
}

func (c *TossClient) path(apiType string) (string, error) {
	p, err := c.paths.Path(Toss, apiType)
	if err != nil {
		return "", fmt.Errorf("%w: %s", errNoPath, apiType)
	}
	return p, nil
}

// fail classifies and logs a failed step. Only the kind and the status reach the log. A rate
// limit failure is not logged here: tossLimits writes its own line, once a minute per group.
func (c *TossClient) fail(ctx context.Context, step string, err error) *APIError {
	e := classify(Toss, step, err)
	if !limited(e) {
		c.logFail(ctx, "[TossInvestClient] 증권사 호출 실패", step, append([]any{"step", step}, failAttrs(e, err)...), e)
	}
	return e
}

// logFail writes the line of a failed step. A Toss that does not answer fails every round, so that
// line comes once a minute per step, with the count of the ones held back as "repeated".
func (c *TossClient) logFail(ctx context.Context, msg, step string, attrs []any, e *APIError) {
	if e.Kind == FailUnavailable {
		log, repeated := c.limits.downDue(step)
		if !log {
			return
		}
		if repeated > 0 {
			attrs = append(attrs, "repeated", repeated)
		}
	}
	slog.ErrorContext(ctx, msg, attrs...)
}

// formEncode is how Spring's FormHttpMessageConverter writes a form value (URLEncoder rules).
func formEncode(s string) string { return jv.URLEncode(s) }

// rateMin and rateMax are far wider than USD→KRW has ever moved: a rate outside them is a broken
// answer, and it would go into the sums of every user for a minute.
const (
	rateMin = 500
	rateMax = 5000
)

// exchangeRate asks Toss for USD→KRW (result.rate) and keeps it in rates. An answer without a
// rate, or with one outside rateMin and rateMax, is a failure too. Everything goes through
// currentRate, which asks once per key.
func (c *TossClient) exchangeRate(ctx context.Context, id pairID, token string) (jv.Decimal, error) {
	rate, err := func() (jv.Decimal, error) {
		path, err := c.path("EXCHANGE_RATE")
		if err != nil {
			return jv.Zero(), err
		}
		url := c.base + jv.PathTemplate(path) + "?" + jv.Query("baseCurrency", USD, "quoteCurrency", KRW)
		resp, err := c.call(ctx, id, groupMarketInfo, get, url, nil, headers(tossJSON, bearer(token))...)
		if err != nil {
			return jv.Zero(), err
		}
		result, err := object(resp["result"])
		if err != nil {
			return jv.Zero(), err
		}
		rate := jv.ToDecimal(result["rate"])
		if rate.Sign() <= 0 {
			return jv.Zero(), errShape
		}
		if n := rate.Float64(); n < rateMin || n > rateMax {
			return jv.Zero(), apiError(Toss, stepExchangeRate, FailResponse, "범위 밖")
		}
		return rate, nil
	}()
	if err != nil {
		e := classify(Toss, stepExchangeRate, err)
		if !limited(e) {
			c.logFail(ctx, "[TossInvestClient] 환율 조회 실패", stepExchangeRate, failAttrs(e, err), e)
		}
		return jv.Zero(), e
	}
	slog.Info("[TossInvestClient] 환율 조회 성공", "usdKrw", rate.String())
	c.rates.put(rate)
	return rate, nil
}

const (
	// rateFor is how long the last rate is used without a call. Toss renews it every minute.
	rateFor = time.Minute
	// rateLastFor is how long the last rate stands in while no new one comes.
	rateLastFor = tossLastFor
	// rateAskMax is how long one ask for a new rate may take, the token and the turn included.
	rateAskMax = 5 * time.Second
)

// keptRate is the last USD→KRW rate and when it came, and the asks for a new one under way. A
// rate is the same for every key, so all keys share it; an ask is per key, so a key that is
// refused, limited or slow holds back no other. The zero value is ready to use.
type keptRate struct {
	mu   sync.Mutex
	rate jv.Decimal
	at   time.Time
	// asking has a channel per key with an ask under way, closed when it ends.
	asking map[pairID]chan struct{}
	// came is closed when the next rate comes, whichever key it is for. Nil until someone waits.
	came chan struct{}
}

func (k *keptRate) put(rate jv.Decimal) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.rate, k.at = rate, time.Now()
	if k.came != nil {
		close(k.came)
		k.came = nil
	}
}

// next is a channel that is closed when the next rate comes. The caller holds k.mu.
func (k *keptRate) next() <-chan struct{} {
	if k.came == nil {
		k.came = make(chan struct{})
	}
	return k.came
}

// others is the asks under way with other keys, and a channel that is closed when the next rate
// comes.
func (k *keptRate) others(id pairID) (asks []<-chan struct{}, came <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for key, done := range k.asking {
		if key != id {
			asks = append(asks, done)
		}
	}
	return asks, k.next()
}

// get is the last rate and when it came, or false when it is not younger than that.
func (k *keptRate) get(younger time.Duration) (jv.Decimal, time.Time, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.rate, k.at, k.under(younger)
}

func (k *keptRate) under(d time.Duration) bool { return !k.at.IsZero() && time.Since(k.at) < d }

// renew runs ask for this key unless one is under way or the rate is under rateFor old, and gives
// a channel that is closed once there is nothing (more) to wait for, and one that is closed when
// the next rate comes, with this key or another. ask puts what it gets. It runs on when the
// request that started it ends, for the others and for the next round, and is ended by rateAskMax
// only.
func (k *keptRate) renew(ctx context.Context, id pairID, ask func(ctx context.Context)) (ended, came <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.under(rateFor) {
		done := make(chan struct{})
		close(done)
		return done, k.next()
	}
	if done, ok := k.asking[id]; ok {
		return done, k.next()
	}
	done := make(chan struct{})
	if k.asking == nil {
		k.asking = map[pairID]chan struct{}{}
	}
	k.asking[id] = done
	go func() {
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rateAskMax)
		defer cancel()
		defer func() {
			k.mu.Lock()
			defer k.mu.Unlock()
			delete(k.asking, id)
			close(done)
		}()
		ask(actx)
	}()
	return done, k.next()
}

// currentRate is the USD→KRW rate under rateFor old, whichever key it came with: the kept one, or
// a new one asked with this key. It waits half of the time ctx has left at most, so that a rate
// that does not come leaves time for the holdings or for another key. When this key gives none,
// it waits within that same time for the asks under way with other keys. False when there is none.
func (c *TossClient) currentRate(ctx context.Context, appKey, appSecret string) (jv.Decimal, bool) {
	if rate, _, ok := c.rates.get(rateFor); ok {
		return rate, true
	}
	if ctx.Err() != nil {
		return jv.Zero(), false
	}
	if deadline, has := ctx.Deadline(); has {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Until(deadline)/2)
		defer cancel()
	}
	id := pairOf(appKey, appSecret)
	done, came := c.rates.renew(ctx, id, func(ctx context.Context) {
		/* the failure is logged where it happens, and the rate is in c.rates */
		_, _ = tossWithToken(ctx, c, stepExchangeRate, appKey, appSecret, func(token string) (jv.Decimal, error) {
			return c.exchangeRate(ctx, id, token)
		})
	})
	select {
	case <-done:
	case <-came:
	case <-ctx.Done():
	}
	asks, came := c.rates.others(id)
	/* looked at after others, so that a rate is either here already or closes came */
	if rate, _, ok := c.rates.get(rateFor); ok {
		return rate, true
	}
	for _, ask := range asks {
		select {
		case <-ask:
			continue
		case <-came:
		case <-ctx.Done():
		}
		break
	}
	rate, _, ok := c.rates.get(rateFor)
	return rate, ok
}

// LastUsdKrw is the last USD→KRW rate any key was given, or false when it is older than
// rateLastFor or there was none.
func (c *TossClient) LastUsdKrw() (jv.Decimal, bool) {
	rate, _, ok := c.rates.get(rateLastFor)
	return rate, ok
}

// UsdKrw is the exchange rate the dashboard converts with (see currentRate), or false when this
// key gives no new one: the caller then tries its next key, and LastUsdKrw after the last.
func (c *TossClient) UsdKrw(ctx context.Context, appKey, appSecret string) (jv.Decimal, bool) {
	return c.currentRate(ctx, appKey, appSecret)
}

// tossAcct is one account of GET ACCOUNTS: its accountSeq (an integer, the value of the
// X-Tossinvest-Account header), its accountType, and the last four characters of its number.
// The full account number is not kept.
type tossAcct struct {
	seq, kind, tail string
}

// voidToken is a shared read that Toss answered with 401, and the token it was sent with. A
// request that waited for the read may hold another one. It does not leave accountsOf.
type voidToken struct {
	token string
	err   error
}

func (e *voidToken) Error() string { return e.err.Error() }

func (e *voidToken) Unwrap() error { return e.err }

// accountsOf is the key's account list (see accountCache): kept for tossAccountsFor, and read
// with GET ACCOUNTS once for all requests waiting on this key. fresh says this call asked Toss.
// A 401 is about the token the read was sent with, so only that one is dropped: a request that
// waited for it with the token the cache holds now reads again with its own.
func (c *TossClient) accountsOf(ctx context.Context, id pairID, token string) (list []tossAcct, fresh bool, err error) {
	for {
		list, fresh, err = c.accounts.obtain(ctx, id,
			func() error { return c.limits.inTime(ctx, id, groupAccount) },
			func(ctx context.Context) ([]tossAcct, error) {
				list, err := c.accountList(ctx, id, token)
				if rejected(err) && statusOf(err) == http.StatusUnauthorized {
					err = &voidToken{token: token, err: err}
				}
				return list, err
			})
		var void *voidToken
		if !errors.As(err, &void) {
			break
		}
		err = void.err
		if void.token == token {
			break
		}
		c.tokens.invalidate(id, void.token)
		if now, ok := c.tokens.get(id); !ok || now != token {
			break
		}
	}
	if err != nil {
		var api *APIError
		if errors.As(err, &api) {
			return nil, false, api
		}
		return nil, false, c.fail(ctx, stepAccounts, err)
	}
	return list, fresh, nil
}

// accountList is GET ACCOUNTS: every account that has an accountSeq, in Toss's order. No such
// account is a FailAccount error. A failure is an APIError that was already logged.
func (c *TossClient) accountList(ctx context.Context, id pairID, token string) ([]tossAcct, error) {
	path, err := c.path("ACCOUNTS")
	if err != nil {
		return nil, c.fail(ctx, stepAccounts, err)
	}
	resp, err := c.call(ctx, id, groupAccount, get, c.base+jv.PathTemplate(path), nil, headers(tossJSON, bearer(token))...)
	if err != nil {
		return nil, c.fail(ctx, stepAccounts, err)
	}
	accounts, err := array(resp["result"])
	if err != nil {
		return nil, c.fail(ctx, stepAccounts, err)
	}
	if len(accounts) == 0 {
		return nil, c.fail(ctx, stepAccounts, apiError(Toss, stepAccounts, FailAccount, "계좌 없음"))
	}
	list := make([]tossAcct, 0, len(accounts))
	for _, x := range accounts {
		m, err := entry(x)
		if err != nil {
			return nil, c.fail(ctx, stepAccounts, err)
		}
		v := m["accountSeq"]
		if v == nil || jv.IsBlank(jv.ToString(v)) {
			continue
		}
		list = append(list, tossAcct{seq: jv.Trim(jv.ToString(v)), kind: jv.Text(m["accountType"]), tail: tail4(jv.Text(m["accountNo"]))})
	}
	if len(list) == 0 {
		return nil, c.fail(ctx, stepAccounts, apiError(Toss, stepAccounts, FailAccount, "accountSeq 없음"))
	}
	return list, nil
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
// logged with its kind only, once per fetched list. fallback says a stored value matched none:
// the user chose an account and gets another one.
func (c *TossClient) accountSeq(ctx context.Context, id pairID, token string, stored *string) (seq string, fallback bool, err error) {
	list, fresh, err := c.accountsOf(ctx, id, token)
	if err != nil {
		return "", false, err
	}
	kind := "blank"
	if !jv.BlankOrNil(stored) {
		for _, a := range list {
			if sameSeq(*stored, a.seq) {
				return a.seq, false, nil
			}
		}
		kind = "no-match"
	}
	if fresh {
		slog.InfoContext(ctx, "[TossInvestClient] 저장된 계좌 값으로 고르지 못해 첫 계좌 사용", "kind", kind, "accounts", len(list))
	}
	return list[0].seq, kind == "no-match", nil
}

// AccountRef is the account FetchTransactionPage reads for this key: its accountSeq, to be passed
// as accountNo so that every page is read from the same account, and ref, which names the account
// itself: the same for every key that opens it. ref is a hash of the accountSeq and the last four
// characters of the account number; accountSeq alone may be the same for two people.
func (c *TossClient) AccountRef(ctx context.Context, appKey, appSecret string, accountNo *string) (seq, ref string, err error) {
	id := pairOf(appKey, appSecret)
	a, err := tossWithToken(ctx, c, stepTransactions, appKey, appSecret, func(token string) (tossAcct, error) {
		seq, _, err := c.accountSeq(ctx, id, token, accountNo)
		if err != nil {
			return tossAcct{}, err
		}
		list, _, err := c.accountsOf(ctx, id, token)
		if err != nil {
			return tossAcct{}, err
		}
		for _, a := range list {
			if a.seq == seq {
				return a, nil
			}
		}
		return tossAcct{}, apiError(Toss, stepAccounts, FailAccount, "계좌 없음")
	})
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(Toss + "\x00" + a.seq + "\x00" + a.tail))
	return a.seq, hex.EncodeToString(sum[:]), nil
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
	id := pairOf(appKey, appSecret)
	return tossWithToken(ctx, c, stepAccounts, appKey, appSecret, func(token string) ([]Account, error) {
		list, _, err := c.accountsOf(ctx, id, token)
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
// holdings overview gives a balance, so an account with no stocks is a real zero. While the
// calls of this key are rate limited, not answered before ctx ends, or answered 5xx (standsIn), the
// last balance (at most tossLastFor old) comes back with Stale set instead of the failure. A key
// Toss refuses or that has no account drops its last balances: they are not shown again later.
// A rate that does not come is never a failure (see converted).
func (c *TossClient) FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error) {
	id := pairOf(appKey, appSecret)
	b, err := tossWithToken(ctx, c, stepBalance, appKey, appSecret, func(token string) (Balance, error) {
		return c.balance(ctx, id, token, accountNo, appKey, appSecret)
	})
	if err == nil {
		if !b.FxMissing {
			c.balances.put(lastOf(id, accountNo), b)
			return b, nil
		}
		/* sums without the foreign part are no last value, and a converted one goes before them */
		if last, ok := c.lastBalance(id, accountNo); ok {
			return last, nil
		}
		return b, nil
	}
	if standsIn(err) {
		if last, ok := c.lastBalance(id, accountNo); ok {
			return last, nil
		}
	}
	if disowned(err) {
		c.balances.forget(id)
	}
	return b, err
}

// disowned reports an answer that says the key is refused or its account is not there.
func disowned(err error) bool {
	var api *APIError
	return errors.As(err, &api) && (api.Kind == FailAuth || api.Kind == FailAccount)
}

// lastBalance is the last balance of an account, marked stale since it came, or since its
// exchange rate came when that was old already.
func (c *TossClient) lastBalance(id pairID, accountNo *string) (Balance, bool) {
	last, at, ok := c.balances.get(lastOf(id, accountNo))
	if ok && !last.Stale {
		last.Stale, last.StaleAt = true, at
	}
	return last, ok
}

// converted reads a holdings answer with the current rate, or without one (has is false) with
// the last rate under rateLastFor old: a balance with foreign stocks is then stale since that
// rate came. With no rate at all its foreign part is left out and FxMissing is set. An account
// without foreign stocks needs no rate and is neither.
func (c *TossClient) converted(resp map[string]any, rate jv.Decimal, has bool) (Balance, error) {
	var old time.Time
	if !has {
		/* another key may have been given a new one meanwhile */
		if last, at, ok := c.rates.get(rateLastFor); ok {
			rate = last
			if time.Since(at) >= rateFor {
				old = at
			}
		} else {
			rate = jv.Zero()
		}
	}
	b, foreign, err := parseTossBalance(resp, rate)
	if err != nil {
		return Balance{}, err
	}
	b.RateStaleAt = old
	if foreign && !old.IsZero() {
		b.Stale, b.StaleAt = true, old
	}
	return b, nil
}

func (c *TossClient) balance(ctx context.Context, id pairID, token string, accountNo *string, appKey, appSecret string) (Balance, error) {
	rate, has := c.currentRate(ctx, appKey, appSecret)
	seq, fallback, err := c.accountSeq(ctx, id, token, accountNo)
	if err != nil {
		return Balance{}, err
	}
	path, err := c.path("HOLDINGS")
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	resp, err := c.call(ctx, id, groupAsset, get, c.base+jv.PathTemplate(path), nil,
		headers(tossJSON, bearer(token), []string{"X-Tossinvest-Account", seq})...)
	if err != nil {
		e := c.fail(ctx, stepBalance, err)
		/* Toss did not take the account: the cached list may be old, so read it again next time */
		if e.Kind == FailResponse || e.Kind == FailAccount {
			c.accounts.forget(id)
		}
		return Balance{}, e
	}
	if resp == nil || resp["result"] == nil {
		return Balance{}, c.fail(ctx, stepBalance, errShape)
	}
	b, err := c.converted(resp, rate, has)
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	b.AccountFallback = fallback
	return b, nil
}

// PlaceOrder only checks the token and account: the real order call was left commented out in
// Java, so a mock answer comes back. A failed check is a FAILED order with the screen text.
func (c *TossClient) PlaceOrder(ctx context.Context, appKey, appSecret string, accountNo, stockCode, orderType, _ *string,
	quantity int64, price *jv.Decimal) (OrderResult, error) {
	token, err := c.token(ctx, appKey, appSecret)
	if err != nil {
		return failedOrder(UserMessage(err)), nil
	}
	if _, _, err := c.accountSeq(ctx, pairOf(appKey, appSecret), token, accountNo); err != nil {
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
	b, _, err := parseTossBalance(raw, rate)
	return b, err
}

// parseTossBalance is ParseTossBalance and whether the account has foreign stocks. When it does
// and rate is zero, the KRW sums lack them and FxMissing is set.
func parseTossBalance(raw map[string]any, rate jv.Decimal) (b Balance, foreign bool, err error) {
	if raw == nil {
		return emptyBalance(), false, nil
	}
	result, err := object(raw["result"])
	if err != nil {
		return Balance{}, false, err
	}
	if result == nil {
		return emptyBalance(), false, nil
	}
	hasRate := rate.Sign() > 0
	hundred := jv.FromInt(100)

	totalKrwPurchase := nestedKrw(result, "totalPurchaseAmount")
	totalUsdPurchase := nestedUsd(result, "totalPurchaseAmount")
	marketValue, err := object(result["marketValue"])
	if err != nil {
		return Balance{}, false, err
	}
	totalKrwEval, totalUsdEval := jv.Zero(), jv.Zero()
	if marketValue != nil {
		totalKrwEval, totalUsdEval = nestedKrw(marketValue, "amount"), nestedUsd(marketValue, "amount")
	}
	pnl, err := object(result["profitLoss"])
	if err != nil {
		return Balance{}, false, err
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

	foreign = !totalUsdEval.IsZero() || !totalUsdPurchase.IsZero() || !totalUsdProfit.IsZero()
	items, err := array(result["items"])
	if err != nil {
		return Balance{}, false, err
	}
	positions := []Position{}
	domEval, domPurchase, forEvalUsd, forEvalKrw, forPurchaseKrw := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()
	for _, x := range items {
		item, err := entry(x)
		if err != nil {
			return Balance{}, false, err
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
			return Balance{}, false, err
		}
		pl, err := object(item["profitLoss"])
		if err != nil {
			return Balance{}, false, err
		}
		evalAmt, purchaseAmt, profitRate, profitAmt := jv.Zero(), jv.Zero(), jv.Zero(), jv.Zero()
		if mv != nil {
			evalAmt, purchaseAmt = jv.ToDecimal(mv["amount"]), jv.ToDecimal(mv["purchaseAmount"])
		}
		if pl != nil {
			profitRate, profitAmt = jv.ToDecimal(pl["rate"]).Mul(hundred), jv.ToDecimal(pl["amount"])
		}
		/* nil, not zero, for a foreign stock without a rate: its worth in won is not known */
		var evalKrw *jv.Decimal
		if cur == USD {
			foreign = true
			forEvalUsd = forEvalUsd.Add(evalAmt)
			if hasRate {
				evalKrw = dec(toKrw(evalAmt, rate))
				forEvalKrw = forEvalKrw.Add(*evalKrw)
				forPurchaseKrw = forPurchaseKrw.Add(toKrw(purchaseAmt, rate))
			}
		} else {
			evalKrw = dec(evalAmt)
			domEval = domEval.Add(evalAmt)
			domPurchase = domPurchase.Add(purchaseAmt)
		}
		positions = append(positions, Position{
			StockCode:           jv.Text(item["symbol"]),
			StockName:           str(jv.Text(item["name"])),
			Market:              str(jv.Text(item["marketCountry"])),
			Currency:            str(cur),
			Quantity:            jv.ToDecimal(item["quantity"]).Trimmed(),
			AvgPrice:            dec(jv.ToDecimal(item["averagePurchasePrice"])),
			CurrentPrice:        dec(jv.ToDecimal(item["lastPrice"])),
			EvaluationAmount:    dec(evalAmt),
			EvaluationAmountKrw: evalKrw,
			ProfitAmount:        dec(profitAmt),
			ProfitRate:          dec(profitRate),
		})
	}
	slog.Info("[TossInvestClient] 파싱 완료", "positions", len(positions), "hasRate", hasRate)
	return Balance{
		TotalEvaluationAmount: dec(trueTotal), TotalPurchaseAmount: dec(truePurchase), TotalProfitAmount: dec(trueProfit),
		TotalProfitRate: dec(overviewRate), DomesticEvaluationKrw: dec(domEval), DomesticPurchaseKrw: dec(domPurchase),
		ForeignEvaluationUsd: dec(forEvalUsd), ForeignEvaluationKrw: dec(forEvalKrw), ForeignPurchaseKrw: dec(forPurchaseKrw),
		UsdKrwRate: dec(rate), Positions: positions, FxMissing: foreign && !hasRate,
	}, foreign, nil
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
	id := pairOf(appKey, appSecret)
	acc, err := tossWithToken(ctx, c, stepCandles, appKey, appSecret, func(token string) ([]Candle, error) {
		return c.candles(ctx, id, token, symbol, interval, targetCount, intraday, country)
	})
	if limited(err) {
		return []Candle{}
	}
	if err != nil {
		slog.Warn("[TossInvestClient] 캔들 조회 실패", "symbol", symbol, "interval", interval, "err", err)
		return []Candle{}
	}
	slog.Info("[TossInvestClient] 캔들 조회 완료", "symbol", symbol, "interval", interval, "count", len(acc))
	return acc
}

// candles pages through the candles. A rejected token on the first page is an error, so the
// page loop can run again with a fresh token; any other failure keeps what was collected.
func (c *TossClient) candles(ctx context.Context, id pairID, token, symbol, interval string, targetCount int, intraday bool,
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
		if before != nil {
			/* before includes the bar it names, which the page before may have ended with */
			want++
		}
		want = min(want, 200)
		q := []string{"symbol", symbol, "interval", interval, "count", strconv.Itoa(want), "adjusted", "true"}
		query := jv.Query(q...)
		if before != nil {
			query += beforeParam(*before)
		}
		resp, err := c.call(ctx, id, groupChart, get, c.base+"/api/v1/candles?"+query, nil, headers(tossJSON, bearer(token))...)
		if err != nil {
			e := classify(Toss, stepCandles, err)
			if len(acc) == 0 && rejected(e) {
				return nil, e
			}
			if limited(e) {
				break
			}
			slog.WarnContext(ctx, "[TossInvestClient] 캔들 조회 실패",
				append([]any{"symbol", symbol, "interval", interval}, failAttrs(e, err)...)...)
			break
		}
		page, next, ok := tossCandles(resp, zone, layout)
		if n := len(acc); n > 0 && len(page) > 0 && page[0].Date == acc[n-1].Date {
			page = page[1:]
		}
		acc = append(acc, page...)
		if !ok || next == nil {
			break
		}
		before = next
	}
	acc = acc[:min(len(acc), targetCount)]
	for i, j := 0, len(acc)-1; i < j; i, j = i+1, j-1 {
		acc[i], acc[j] = acc[j], acc[i]
	}
	return acc, nil
}

// beforeParam is the before of a candle query. The "+" of its time zone goes as %2B, as Toss asks:
// a bare one reads as a space, and the page is refused.
func beforeParam(before string) string {
	return "&" + strings.ReplaceAll(jv.Query("before", before), "+", "%2B")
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
