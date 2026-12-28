package broker

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
)

// tossGroup is a Toss rate limit group. Toss counts the calls of one client (one app key) per
// group and per second; each API names its group at the end of its description in the OpenAPI
// document.
type tossGroup string

const (
	groupAuth         tossGroup = "AUTH"
	groupAccount      tossGroup = "ACCOUNT"
	groupAsset        tossGroup = "ASSET"
	groupOrderHistory tossGroup = "ORDER_HISTORY"
	groupTransaction  tossGroup = "TRANSACTION"
	groupMarketInfo   tossGroup = "MARKET_INFO"
	groupChart        tossGroup = "MARKET_DATA_CHART"
	groupMarketData   tossGroup = "MARKET_DATA"
	groupStock        tossGroup = "STOCK"
	groupIndicator    tossGroup = "MARKET_INDICATOR"
	/* the candles of the indicators are counted apart from their prices */
	groupIndicatorChart tossGroup = "MARKET_INDICATOR_CHART"
)

// tossEvery is the gap kept between two calls of one group with one key: a little under the
// limit Toss documents (overview.md "Rate Limits", read 2026-12-25), since calls sent evenly can
// still arrive closer together. A new Toss call has to name its group here.
var tossEvery = map[tossGroup]time.Duration{
	/* AUTH: 5 a second, sent 4 a second */
	groupAuth: 250 * time.Millisecond,
	/* ACCOUNT: 1 a second, sent 0.8 a second */
	groupAccount: 1250 * time.Millisecond,
	/* ASSET: 5 a second, sent 4 a second */
	groupAsset: 250 * time.Millisecond,
	/* ORDER_HISTORY: 5 a second, sent 4 a second */
	groupOrderHistory: 250 * time.Millisecond,
	/* TRANSACTION: 5 a second, sent 4 a second */
	groupTransaction: 250 * time.Millisecond,
	/* MARKET_INFO: 3 a second, sent 2 a second */
	groupMarketInfo: 500 * time.Millisecond,
	/* MARKET_DATA_CHART: 20 a second, sent 16 a second */
	groupChart: time.Second / 16,
	/* MARKET_DATA: 15 a second, sent 12 a second */
	groupMarketData: time.Second / 12,
	/* STOCK: 5 a second, sent 4 a second */
	groupStock: 250 * time.Millisecond,
	/* MARKET_INDICATOR: 10 a second, sent 8 a second */
	groupIndicator: 125 * time.Millisecond,
	/* MARKET_INDICATOR_CHART: 5 a second, sent 4 a second */
	groupIndicatorChart: 250 * time.Millisecond,
}

// tossEveryUnknown is the gap of a group missing from tossEvery: the slowest one.
const tossEveryUnknown = 1250 * time.Millisecond

const (
	// tossWaitMax is how long one call waits for its turn. A call that would wait longer, or
	// past its context's deadline, fails as errTossBusy without being sent.
	tossWaitMax = 10 * time.Second
	// tossPauseBase is the first pause of a group after a 429 without Retry-After; it doubles
	// with every 429 in a row up to tossPauseMax.
	tossPauseBase = time.Second
	tossPauseMax  = 30 * time.Second
	// tossRetryAfterMax caps a Retry-After Toss sends.
	tossRetryAfterMax = 60 * time.Second
	// tossLimitLogEvery is how often one kind of rate limit line is logged per group.
	tossLimitLogEvery = 60 * time.Second
	// laneIdle is how long an unused lane is kept once there are laneMax of them.
	laneIdle = 10 * time.Minute
	laneMax  = 256
)

// errTossBusy is a Toss call that was not sent because its turn was too far away: the group is
// full, or paused after a 429.
var errTossBusy = errors.New("토스 호출 한도 대기")

// detailBusy is the APIError detail of errTossBusy.
const detailBusy = "호출 한도 대기"

// limited reports a failure that came from the rate limit: Toss answered 429, or the call was
// not sent (errTossBusy). The key is fine, so the last values may be shown meanwhile.
func limited(err error) bool {
	var api *APIError
	if errors.As(err, &api) {
		return api.Status == http.StatusTooManyRequests || api.Detail == detailBusy
	}
	return errors.Is(err, errTossBusy)
}

// standsIn reports a failure during which the last answer may be shown instead: the rate limit, or
// a broker that did not answer or answered 5xx. Any other failure is an answer about the key, the
// account or the request, and hiding that behind old values would be wrong.
func standsIn(err error) bool {
	var api *APIError
	return limited(err) || errors.As(err, &api) && api.Kind == FailUnavailable
}

type laneKey struct {
	id    pairID
	group tossGroup
}

// lane is the calls of one group with one key: when the next may go, until when the group
// rests after a 429, and how many 429s came in a row.
type lane struct {
	next    time.Time
	paused  time.Time
	strikes int
	used    time.Time
}

// tossLimits spaces the Toss calls of every key and group. Everything that calls Toss with a key
// (dashboard, stream, brief, chart, the token of the quote connection) goes through the one
// TossClient and so through the same lanes. The zero value is ready to use.
type tossLimits struct {
	mu    sync.Mutex
	lanes map[laneKey]*lane
	logs  map[string]*limitLog
}

type limitLog struct {
	at   time.Time
	held int
}

func (l *tossLimits) lane(k laneKey, now time.Time) *lane {
	if l.lanes == nil {
		l.lanes = map[laneKey]*lane{}
	}
	ln, ok := l.lanes[k]
	if !ok {
		if len(l.lanes) >= laneMax {
			for old, x := range l.lanes {
				if now.Sub(x.used) >= laneIdle {
					delete(l.lanes, old)
				}
			}
		}
		ln = &lane{}
		l.lanes[k] = ln
	}
	ln.used = now
	return ln
}

func every(group tossGroup) time.Duration {
	if d, ok := tossEvery[group]; ok {
		return d
	}
	return tossEveryUnknown
}

// turn is when the next call of a lane may go. ok is false when that is more than tossWaitMax away
// or past ctx's deadline; it is logged once a minute per group. The caller holds l.mu.
func (l *tossLimits) turn(ctx context.Context, ln *lane, group tossGroup, now time.Time) (at time.Time, ok bool) {
	at = now
	if ln.next.After(at) {
		at = ln.next
	}
	if ln.paused.After(at) {
		at = ln.paused
	}
	d := at.Sub(now)
	deadline, has := ctx.Deadline()
	if d <= tossWaitMax && !(has && at.After(deadline)) {
		return at, true
	}
	if log, repeated := l.logDue("busy:"+string(group), now); log {
		slog.WarnContext(ctx, "[TossInvestClient] 호출 차례를 기다리지 못하고 실패", limitAttrs(group, "waitMs", d, repeated)...)
	}
	return at, false
}

// ended is ctx's error once ctx is over, also in the moment its deadline passed but its timer
// did not fire yet: that is a request out of time, not a turn too far away.
func ended(ctx context.Context, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, has := ctx.Deadline(); has && !now.Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

// inTime reports, without taking a turn, that a call sent now would get its turn before ctx's
// deadline: errTossBusy when not, or ctx's error when ctx is over. A shared call runs without the
// deadline of the request that starts it, so that request asks here first.
func (l *tossLimits) inTime(ctx context.Context, id pairID, group tossGroup) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if err := ended(ctx, now); err != nil {
		return err
	}
	if _, ok := l.turn(ctx, l.lane(laneKey{id, group}, now), group, now); !ok {
		return errTossBusy
	}
	return nil
}

// wait blocks until this call's turn in its lane. It fails with errTossBusy when the turn is
// more than tossWaitMax away or past ctx's deadline, and with ctx's error when ctx ends first.
func (l *tossLimits) wait(ctx context.Context, id pairID, group tossGroup) error {
	k := laneKey{id, group}
	for {
		l.mu.Lock()
		now := time.Now()
		if err := ended(ctx, now); err != nil {
			l.mu.Unlock()
			return err
		}
		ln := l.lane(k, now)
		at, ok := l.turn(ctx, ln, group, now)
		if !ok {
			l.mu.Unlock()
			return errTossBusy
		}
		d := at.Sub(now)
		ln.next = at.Add(every(group))
		l.mu.Unlock()
		if d <= 0 {
			return nil
		}
		t := time.NewTimer(d)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
		/* a 429 that came while this call waited moved the lane: take a new turn */
		l.mu.Lock()
		resting := l.lane(k, time.Now()).paused.After(time.Now())
		l.mu.Unlock()
		if !resting {
			return nil
		}
	}
}

// passed ends the run of 429s of a lane.
func (l *tossLimits) passed(id pairID, group tossGroup) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lane(laneKey{id, group}, time.Now()).strikes = 0
}

// refused rests the lane after a 429: for Retry-After when Toss sent one, or tossPauseBase
// doubled with every 429 in a row. The token group (AUTH) rests tossRefusalPause without a
// Retry-After, since asking for tokens again and again risks a lockout. The log line has the
// group and the pause only, once a minute per group.
func (l *tossLimits) refused(ctx context.Context, id pairID, group tossGroup, retryAfter string) {
	l.mu.Lock()
	now := time.Now()
	ln := l.lane(laneKey{id, group}, now)
	ln.strikes++
	pause, ok := retryAfterOf(retryAfter)
	if !ok {
		switch {
		case group == groupAuth:
			pause = tossRefusalPause
		case ln.strikes <= 5:
			pause = tossPauseBase << (ln.strikes - 1)
		default:
			pause = tossPauseMax
		}
	}
	if until := now.Add(pause); until.After(ln.paused) {
		ln.paused = until
	}
	log, repeated := l.logDue("429:"+string(group), now)
	l.mu.Unlock()
	if log {
		slog.WarnContext(ctx, "[TossInvestClient] 호출 한도 초과(429), 묶음을 쉼", limitAttrs(group, "pauseMs", pause, repeated)...)
	}
}

func limitAttrs(group tossGroup, name string, d time.Duration, repeated int) []any {
	attrs := []any{"group", string(group), name, d.Milliseconds()}
	if repeated > 0 {
		attrs = append(attrs, "repeated", repeated)
	}
	return attrs
}

// logDue lets one line of a kind through in tossLimitLogEvery and counts the ones held back.
// The caller holds l.mu.
func (l *tossLimits) logDue(kind string, now time.Time) (bool, int) {
	if l.logs == nil {
		l.logs = map[string]*limitLog{}
	}
	e := l.logs[kind]
	if e != nil && now.Sub(e.at) < tossLimitLogEvery {
		e.held++
		return false, 0
	}
	repeated := 0
	if e != nil {
		repeated = e.held
	}
	l.logs[kind] = &limitLog{at: now}
	return true, repeated
}

// downDue is logDue for the line of a broker that does not answer, by step.
func (l *tossLimits) downDue(step string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.logDue("down:"+step, time.Now())
}

// retryAfterOf reads a Retry-After of whole or fractional seconds, capped at tossRetryAfterMax.
// Anything else (missing, a date, zero or less) is not used.
func retryAfterOf(v string) (time.Duration, bool) {
	secs, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || !(secs > 0) {
		return 0, false
	}
	if secs > tossRetryAfterMax.Seconds() {
		return tossRetryAfterMax, true
	}
	return time.Duration(secs * float64(time.Second)), true
}

// sender is callMap; a test puts a Toss made of a function in its place.
type sender func(ctx context.Context, method, url string, body []byte, headers ...string) (map[string]any, error)

// call sends one Toss request in its group's turn. A 429 rests the group, and a GET goes once
// more after the rest; a second 429 is the answer. Any other method is not sent again: the 429 is
// its answer, so a request that changes something (an order) can never go out twice. A turn too
// far away is errTossBusy.
func (c *TossClient) call(ctx context.Context, id pairID, group tossGroup, method, url string, body []byte,
	headers ...string) (map[string]any, error) {
	resp, _, err := c.callAt(ctx, id, group, method, url, body, headers...)
	return resp, err
}

// callAt is call and when the request that got the answer went out: after the wait for its turn,
// and for a GET sent again after a 429 the time of the second one. Zero when nothing was sent.
func (c *TossClient) callAt(ctx context.Context, id pairID, group tossGroup, method, url string, body []byte,
	headers ...string) (resp map[string]any, sentAt time.Time, err error) {
	send := c.send
	if send == nil {
		send = callMap
	}
	for try := 0; ; try++ {
		if err := c.limits.wait(ctx, id, group); err != nil {
			return nil, sentAt, err
		}
		sentAt = time.Now()
		resp, err := send(ctx, method, url, body, headers...)
		var st *httpx.StatusError
		if !errors.As(err, &st) || st.Status != http.StatusTooManyRequests {
			if err == nil {
				c.limits.passed(id, group)
			}
			return resp, sentAt, err
		}
		c.limits.refused(ctx, id, group, st.RetryAfter)
		if try > 0 || method != get {
			return nil, sentAt, err
		}
	}
}

// tossAccountsFor is how long the account list of a key is reused.
const tossAccountsFor = 10 * time.Minute

// accountCache keeps the account list (in Toss's order) of each pair of
// app key and secret for tossAccountsFor, so that a round does not spend an ACCOUNT call. A pair's
// list is read once at a time, for all requests that wait for it. The zero value is ready to use.
type accountCache struct {
	mu      sync.Mutex
	m       map[pairID]cachedAccounts
	reading map[pairID]*accountRead
	// now is time.Now when nil.
	now func() time.Time
}

func (a *accountCache) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// accountRead is one read under way and the requests waiting for it. list and err are set before
// done closes. cancel ends the call once nobody waits any more.
type accountRead struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiting int
	list    []tossAcct
	err     error
}

type cachedAccounts struct {
	seqs  []tossAcct
	until time.Time
}

func (a *accountCache) get(id pairID) ([]tossAcct, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.m[id]
	if !ok || !a.clock().Before(c.until) {
		return nil, false
	}
	return c.seqs, true
}

func (a *accountCache) forget(id pairID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.m, id)
}

// obtain answers the pair's cached list, or reads it with fetch once for all requests waiting on
// this pair; fresh says this request started the read. Like tokenCache.obtain, a request whose
// ctx ends stops waiting with ctx's error while the read goes on for the others: fetch gets a
// context without the deadline of the request that started it, canceled only when no request waits
// any more. inTime is asked before a read starts and refuses one that would come too late for
// this request. A failure and an empty list are not kept.
func (a *accountCache) obtain(ctx context.Context, id pairID, inTime func() error,
	fetch func(ctx context.Context) ([]tossAcct, error)) (list []tossAcct, fresh bool, err error) {
	if list, ok := a.get(id); ok {
		return list, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	a.mu.Lock()
	/* a read that ended since the look above left its list here */
	if c, ok := a.m[id]; ok && a.clock().Before(c.until) {
		a.mu.Unlock()
		return c.seqs, false, nil
	}
	r := a.reading[id]
	if r == nil {
		if err := inTime(); err != nil {
			a.mu.Unlock()
			return nil, false, err
		}
		rctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		r = &accountRead{done: make(chan struct{}), cancel: cancel}
		if a.reading == nil {
			a.reading = map[pairID]*accountRead{}
		}
		a.reading[id] = r
		fresh = true
		go a.run(rctx, id, r, fetch)
	}
	r.waiting++
	a.mu.Unlock()
	select {
	case <-r.done:
		return r.list, fresh, r.err
	case <-ctx.Done():
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r.waiting--
	if r.waiting == 0 {
		r.cancel()
		if a.reading[id] == r {
			delete(a.reading, id)
		}
	}
	return nil, false, ctx.Err()
}

// run makes the call of r and hands its result to everyone waiting. A read nobody waited for to
// the end leaves nothing in the cache.
func (a *accountCache) run(ctx context.Context, id pairID, r *accountRead, fetch func(ctx context.Context) ([]tossAcct, error)) {
	defer r.cancel()
	list, err := fetch(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	r.list, r.err = list, err
	if a.reading[id] == r {
		delete(a.reading, id)
		if err == nil && len(list) > 0 {
			if a.m == nil {
				a.m = map[pairID]cachedAccounts{}
			}
			a.m[id] = cachedAccounts{seqs: list, until: a.clock().Add(tossAccountsFor)}
		}
	}
	close(r.done)
}

// tossLastFor is how long the last answer of an account stands in while its calls are limited or
// not answered (see standsIn).
// After that the failure shows.
const tossLastFor = 10 * time.Minute

type lastKey struct {
	id      pairID
	account string
}

// lastGood keeps the last answer per key and account. The zero value is ready to use.
type lastGood[T any] struct {
	mu sync.Mutex
	m  map[lastKey]lastAnswer[T]
}

type lastAnswer[T any] struct {
	v  T
	at time.Time
}

func lastOf(id pairID, accountNo *string) lastKey {
	if accountNo == nil {
		return lastKey{id: id}
	}
	return lastKey{id: id, account: *accountNo}
}

func (l *lastGood[T]) put(k lastKey, v T) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[lastKey]lastAnswer[T]{}
	}
	l.m[k] = lastAnswer[T]{v: v, at: time.Now()}
}

// get answers the last answer and when it came.
func (l *lastGood[T]) get(k lastKey) (T, time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, ok := l.m[k]
	if !ok || time.Since(a.at) >= tossLastFor {
		delete(l.m, k)
		var zero T
		return zero, time.Time{}, false
	}
	return a.v, a.at, true
}

// TradesNotNew is the error FetchTransactions gives together with trades that are not a new
// answer: the last ones the broker gave (At says when), or none (At is zero) when the call
// failed and there are none to stand in. The balance of the same round is not touched by it.
type TradesNotNew struct {
	At time.Time
}

func (*TradesNotNew) Error() string { return "체결내역을 새로 받지 못함" }

func (l *lastGood[T]) forget(id pairID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k := range l.m {
		if k.id == id {
			delete(l.m, k)
		}
	}
}
