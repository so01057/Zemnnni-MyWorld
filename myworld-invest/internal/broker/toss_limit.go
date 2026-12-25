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

// wait blocks until this call's turn in its lane. It fails with errTossBusy when the turn is
// more than tossWaitMax away or past ctx's deadline, and with ctx's error when ctx ends first.
func (l *tossLimits) wait(ctx context.Context, id pairID, group tossGroup) error {
	k := laneKey{id, group}
	for {
		l.mu.Lock()
		now := time.Now()
		ln := l.lane(k, now)
		at := now
		if ln.next.After(at) {
			at = ln.next
		}
		if ln.paused.After(at) {
			at = ln.paused
		}
		d := at.Sub(now)
		deadline, has := ctx.Deadline()
		if d > tossWaitMax || has && at.After(deadline) {
			log, repeated := l.logDue("busy:"+string(group), now)
			l.mu.Unlock()
			if log {
				slog.WarnContext(ctx, "[TossInvestClient] 호출 차례를 기다리지 못하고 실패", limitAttrs(group, "waitMs", d, repeated)...)
			}
			return errTossBusy
		}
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
	send := c.send
	if send == nil {
		send = callMap
	}
	for try := 0; ; try++ {
		if err := c.limits.wait(ctx, id, group); err != nil {
			return nil, err
		}
		resp, err := send(ctx, method, url, body, headers...)
		var st *httpx.StatusError
		if !errors.As(err, &st) || st.Status != http.StatusTooManyRequests {
			if err == nil {
				c.limits.passed(id, group)
			}
			return resp, err
		}
		c.limits.refused(ctx, id, group, st.RetryAfter)
		if try > 0 || method != get {
			return nil, err
		}
	}
}

// tossAccountsFor is how long the account list of a key is reused.
const tossAccountsFor = 10 * time.Minute

// accountCache keeps the account list (in Toss's order) of each pair of
// app key and secret for tossAccountsFor, so that a round does not spend an ACCOUNT call. One
// request per pair reads the list while the others wait for it. The zero value is ready to use.
type accountCache struct {
	mu    sync.Mutex
	m     map[pairID]cachedAccounts
	turns map[pairID]chan struct{}
	// now is time.Now when nil.
	now func() time.Time
}

func (a *accountCache) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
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

func (a *accountCache) put(id pairID, seqs []tossAcct) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.m == nil {
		a.m = map[pairID]cachedAccounts{}
	}
	a.m[id] = cachedAccounts{seqs: seqs, until: a.clock().Add(tossAccountsFor)}
}

func (a *accountCache) forget(id pairID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.m, id)
}

func (a *accountCache) turn(id pairID) chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.turns == nil {
		a.turns = map[pairID]chan struct{}{}
	}
	t, ok := a.turns[id]
	if !ok {
		t = make(chan struct{}, 1)
		a.turns[id] = t
	}
	return t
}

// obtain answers the pair's cached list, or reads it with fetch once for all requests waiting
// on this pair. A failure and an empty list are not kept.
func (a *accountCache) obtain(ctx context.Context, id pairID, fetch func() ([]tossAcct, error)) ([]tossAcct, error) {
	if seqs, ok := a.get(id); ok {
		return seqs, nil
	}
	turn := a.turn(id)
	select {
	case turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-turn }()
	if seqs, ok := a.get(id); ok {
		return seqs, nil
	}
	seqs, err := fetch()
	if err != nil {
		return nil, err
	}
	if len(seqs) > 0 {
		a.put(id, seqs)
	}
	return seqs, nil
}

// tossLastFor is how long the last answer of an account stands in while its calls are limited.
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
