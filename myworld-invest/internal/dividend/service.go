package dividend

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

const (
	/* a screen that opens collects again when the last collection is older than this */
	freshFor = time.Hour
	/* a collection that failed is not tried again for this long */
	retryAfter = time.Minute
	/* a screen waits this long for the collection it started, then shows what is stored */
	screenWait = 5 * time.Second
	/* one collection of one user */
	collectLimit = 3 * time.Minute
	/* a later collection reads this many days before the last one again: Toss may list a line late */
	overlapDays = 7
	/* a gone line has the whole history read for this many days after it was first missing. A line
	Toss really deleted never comes back, so without an end its account would be read whole every day */
	missedDays = 14
	/* lines on a page: the most Toss gives */
	pageLines = 100
	/* pages one collection of one account reads at most */
	pagesMax = 200
	/* the summary waits this long for the exchange rate */
	rateWait = 5 * time.Second
	/* the daily collection: 07:30 KST, after Toss's settlement run in the early morning */
	dailyHour, dailyMinute = 7, 30
	/* items on a page of List */
	listLines = 50
	/* stock_code is varchar(50) */
	maxStockCode = 50
)

var kst = mustZone("Asia/Seoul")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// Errors of the dividend API.
var (
	ErrQuery = &response.Error{Status: http.StatusBadRequest, Code: "INV026",
		Detail: "배당 조회 조건이 올바르지 않습니다. 연도와 종목을 확인해 주세요."}
	ErrCursor = &response.Error{Status: http.StatusBadRequest, Code: "INV027",
		Detail: "배당 내역을 이어서 불러올 수 없습니다. 처음부터 다시 불러와 주세요."}
)

// Keys gives the user's active Toss keys with plain secrets (broker.KeyService).
type Keys interface {
	Decrypted(ctx context.Context, userID string) (keys []broker.Key, skipped []broker.Key, err error)
}

// Toss is what this package asks of Toss (broker.TossClient). Every call goes through the rate
// limits the dashboard uses too.
type Toss interface {
	broker.TxPager
	AccountRef(ctx context.Context, appKey, appSecret string, accountNo *string) (seq, ref string, err error)
	UsdKrw(ctx context.Context, appKey, appSecret string) (jv.Decimal, bool)
	LastUsdKrw() (jv.Decimal, bool)
}

// Store is inv_dividend_receipt and inv_dividend_sync (Repository).
type Store interface {
	Due(ctx context.Context, userID string, before time.Time) ([]string, error)
	DueUsers(ctx context.Context, before time.Time) ([]string, error)
	Since(ctx context.Context, keyID, accountRef string, goneSince time.Time) (last, whole *time.Time, missing bool, err error)
	Stored(ctx context.Context, userID string, txKeys []string) (int, error)
	CollectedAt(ctx context.Context, userID string) (*time.Time, error)
	Save(ctx context.Context, b Batch) (added int, err error)
	Sums(ctx context.Context, userID string, year int) ([]Sum, error)
	List(ctx context.Context, userID, stockCode string, after *Spot, limit int) ([]Receipt, error)
}

// Service collects the dividends a user received and answers for them.
type Service struct {
	store Store
	keys  Keys
	toss  Toss
	now   func() time.Time
	wait  time.Duration

	mu sync.Mutex
	/* the collection under way, by user */
	running map[string]*run
	/* when the last collection of a user failed */
	failed map[string]time.Time
}

// run is one collection under way. ok is set before done closes.
type run struct {
	done chan struct{}
	ok   bool
	/* stale: the user's keys changed meanwhile, so its failure says nothing about the new ones */
	stale bool
}

func NewService(store Store, keys Keys, toss Toss) *Service {
	return &Service{store: store, keys: keys, toss: toss, now: httpx.Now, wait: screenWait,
		running: map[string]*run{}, failed: map[string]time.Time{}}
}

// Progress says how new the stored dividends are.
type Progress struct {
	// CollectedAt is when every key was last read to the end (UTC): what was paid before it is in.
	// Null while a key was never read to the end, and on the later pages of a list.
	CollectedAt *time.Time `json:"collectedAt"`
	// Collecting is true while a collection still runs: asking again later may show more.
	Collecting bool `json:"collecting"`
	// CollectFailed is true when the last collection could not read every account.
	CollectFailed bool `json:"collectFailed"`
}

// KeysChanged lets the next screen collect right away after the user changed a key, though the
// last collection failed.
func (s *Service) KeysChanged(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failed, userID)
	if r := s.running[userID]; r != nil {
		r.stale = true
	}
}

// refresh collects what is new when a key of the user was not read for freshFor, and waits for
// it up to s.wait. The collection goes on when the wait or the request ends. A collection that
// failed is not started again within retryAfter.
func (s *Service) refresh(ctx context.Context, userID string) (Progress, error) {
	due, err := s.store.Due(ctx, userID, s.now().Add(-freshFor))
	if err != nil {
		return Progress{}, err
	}
	var p Progress
	if len(due) > 0 {
		r := s.start(ctx, userID, due)
		if r == nil {
			p.CollectFailed = true
		} else {
			t := time.NewTimer(s.wait)
			defer t.Stop()
			select {
			case <-r.done:
				p.CollectFailed = !r.ok
			case <-t.C:
				p.Collecting = true
			case <-ctx.Done():
				return Progress{}, ctx.Err()
			}
		}
	}
	at, err := s.store.CollectedAt(ctx, userID)
	if err != nil {
		return Progress{}, err
	}
	if at != nil {
		u := at.UTC().Truncate(time.Second)
		p.CollectedAt = &u
	}
	return p, nil
}

// start gives the user's collection under way, or starts one of the keys in due. Nil means the
// last one failed less than retryAfter ago.
func (s *Service) start(ctx context.Context, userID string, due []string) *run {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.running[userID]; r != nil {
		return r
	}
	now := s.now()
	for id, at := range s.failed {
		if now.Sub(at) >= retryAfter {
			delete(s.failed, id)
		}
	}
	if _, resting := s.failed[userID]; resting {
		return nil
	}
	r := &run{done: make(chan struct{})}
	s.running[userID] = r
	go func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), collectLimit)
		defer cancel()
		ok := s.collect(cctx, userID, due)
		s.mu.Lock()
		defer s.mu.Unlock()
		r.ok = ok
		delete(s.running, userID)
		if !ok && !r.stale {
			s.failed[userID] = s.now()
		}
		close(r.done)
	}()
	return r
}

// collect reads the user's keys in due one after another. A key that fails does not stop the
// others; it reports whether every one was read and stored to the end.
func (s *Service) collect(ctx context.Context, userID string, due []string) bool {
	keys, _, err := s.keys.Decrypted(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "[DividendService] 증권사 키 조회 실패", "userId", userID, "error", logsafe.Error(err))
		return false
	}
	left := len(due)
	for _, k := range keys {
		if !slices.Contains(due, k.ID) {
			continue
		}
		added, complete, err := s.collectKey(ctx, k)
		if err != nil {
			kind := "OTHER"
			var api *broker.APIError
			if errors.As(err, &api) {
				kind = string(api.Kind)
				slog.WarnContext(ctx, "[DividendService] 배당 모으기 실패", "keyId", k.ID, "kind", kind)
			} else {
				slog.WarnContext(ctx, "[DividendService] 배당 모으기 실패", "keyId", k.ID, "kind", kind, "error", logsafe.Error(err))
			}
			continue
		}
		slog.InfoContext(ctx, "[DividendService] 배당 모으기 완료", "keyId", k.ID, "added", added, "complete", complete)
		if complete {
			left--
		}
	}
	return left == 0
}

// collectKey reads the dividends of the key's account and brings the stored ones in line: the
// whole history the first time and once a week (Toss sets no lower bound on the date when from is
// left out), else only from overlapDays before the last complete collection. While a line of the
// account is missing (see Since and missedDays) the whole history is read too, so one Toss left
// out for a moment counts again the next day. A cancellation not stored yet does the same, since
// the dividend it undoes may be of any day. Nothing is stored unless every page came.
func (s *Service) collectKey(ctx context.Context, k broker.Key) (added int, complete bool, err error) {
	started := s.now()
	seq, ref, err := s.toss.AccountRef(ctx, k.AppKey, k.AppSecret, k.AccountNo)
	if err != nil {
		return 0, false, err
	}
	last, whole, missing, err := s.store.Since(ctx, k.ID, ref, started.UTC().AddDate(0, 0, -missedDays))
	if err != nil {
		return 0, false, err
	}
	from := ""
	if last != nil && whole != nil && !missing && !whole.Before(LastWeekly(started)) {
		from = last.In(kst).AddDate(0, 0, -overlapDays).Format(time.DateOnly)
	}
	rows, complete, err := s.readSince(ctx, k, seq, ref, from)
	if err != nil {
		return 0, false, err
	}
	if from != "" {
		var cancels []string
		for _, x := range rows {
			if x.Cancelled {
				cancels = append(cancels, x.TxKey)
			}
		}
		if len(cancels) > 0 {
			known, err := s.store.Stored(ctx, k.UserID, cancels)
			if err != nil {
				return 0, false, err
			}
			if known < len(cancels) {
				from = ""
				if rows, complete, err = s.readSince(ctx, k, seq, ref, from); err != nil {
					return 0, false, err
				}
			}
		}
	}
	added, err = s.store.Save(ctx, Batch{KeyID: k.ID, UserID: k.UserID, AccountRef: ref, From: from, Rows: rows, CollectedAt: started, Complete: complete})
	return added, complete, err
}

// readSince gives the dividends settled since from ("" for all) as rows. complete is false when
// that reading, or the one of a doubtful day, stopped before the end.
func (s *Service) readSince(ctx context.Context, k broker.Key, seq, ref, from string) (rows []Receipt, complete bool, err error) {
	all, complete, err := s.read(ctx, k, seq, ref, from, "", pagesMax)
	if err != nil {
		return nil, false, err
	}
	for _, day := range all.doubtful() {
		one, ended, err := s.read(ctx, k, seq, ref, day, day, pagesMax)
		if err != nil {
			return nil, false, err
		}
		all.settle(one)
		complete = complete && ended
	}
	rows, bad := all.receipts(k)
	if bad > 0 {
		slog.WarnContext(ctx, "[DividendService] 지급일을 읽지 못한 배당을 건너뜀", "keyId", k.ID, "count", bad)
	}
	return rows, complete, nil
}

// read counts the dividends of one account between two days ("" for no bound) over every page.
// complete is false when it stopped before the end: a cursor came back a second time, or there
// were more than most pages.
func (s *Service) read(ctx context.Context, k broker.Key, seq, ref, from, to string, most int) (*tally, bool, error) {
	out := newTally(ref)
	q := broker.TxQuery{Types: []string{broker.TxDividend}, From: from, To: to, Limit: pageLines}
	seen := map[string]bool{}
	for n := range most {
		page, err := s.toss.FetchTransactionPage(ctx, k.AppKey, k.AppSecret, &seq, q)
		if err != nil {
			return nil, false, err
		}
		out.add(n, page.Items)
		if page.Stopped {
			return out, false, nil
		}
		if page.Next == "" {
			return out, true, nil
		}
		if seen[page.Next] {
			slog.WarnContext(ctx, "[DividendService] 지난 cursor가 되돌아와 배당 읽기를 멈춤", "keyId", k.ID)
			return out, false, nil
		}
		seen[page.Next] = true
		q.Cursor = page.Next
	}
	slog.WarnContext(ctx, "[DividendService] 배당 쪽이 너무 많아 읽기를 멈춤", "keyId", k.ID, "pages", most)
	return out, false, nil
}

// Run collects for every user with a Toss key once a day, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	for {
		t := time.NewTimer(time.Until(NextDaily(time.Now())))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
		s.CollectAll(ctx)
	}
}

// NextDaily is the next 07:30 KST strictly after now.
func NextDaily(now time.Time) time.Time {
	n := now.In(kst)
	t := time.Date(n.Year(), n.Month(), n.Day(), dailyHour, dailyMinute, 0, 0, kst)
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}

// LastWeekly is the last Sunday 07:30 KST, not after now. An account not read from the very start
// since then is read so by its next collection: the daily one of that Sunday, or a later one when
// that did not run or failed.
func LastWeekly(now time.Time) time.Time {
	n := now.In(kst)
	t := time.Date(n.Year(), n.Month(), n.Day()-int(n.Weekday()), dailyHour, dailyMinute, 0, 0, kst)
	if t.After(now) {
		t = t.AddDate(0, 0, -7)
	}
	return t
}

// CollectAll collects for every user with a key not read for freshFor, one user at a time.
func (s *Service) CollectAll(ctx context.Context) {
	before := s.now().Add(-freshFor)
	users, err := s.store.DueUsers(ctx, before)
	if err != nil {
		slog.ErrorContext(ctx, "[DividendService] 배당을 모을 사용자 조회 실패", "error", logsafe.Error(err))
		return
	}
	for _, userID := range users {
		due, err := s.store.Due(ctx, userID, before)
		if err != nil {
			slog.ErrorContext(ctx, "[DividendService] 배당을 모을 키 조회 실패", "userId", userID, "error", logsafe.Error(err))
			continue
		}
		if len(due) == 0 {
			continue
		}
		r := s.start(ctx, userID, due)
		if r == nil {
			continue
		}
		select {
		case <-r.done:
		case <-ctx.Done():
			return
		}
	}
}

// Summary is the user's dividends paid in year (0: this year in KST). It collects first when the
// stored ones may be old (see refresh).
func (s *Service) Summary(ctx context.Context, userID string, year int) (Summary, error) {
	if year == 0 {
		year = s.now().In(kst).Year()
	}
	if year < 1900 || year > 2999 {
		return Summary{}, ErrQuery
	}
	p, err := s.refresh(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	sums, err := s.store.Sums(ctx, userID, year)
	if err != nil {
		return Summary{}, err
	}
	var rate *jv.Decimal
	if slices.ContainsFunc(sums, func(x Sum) bool { return x.Currency == broker.USD }) {
		if rate, err = s.rate(ctx, userID); err != nil {
			return Summary{}, err
		}
	}
	out := summarize(year, sums, rate)
	out.Progress = p
	return out, nil
}

// rate is the USD→KRW rate of now, from the same place the dashboard has it, or nil.
func (s *Service) rate(ctx context.Context, userID string) (*jv.Decimal, error) {
	keys, _, err := s.keys.Decrypted(ctx, userID)
	if err != nil {
		return nil, err
	}
	rctx, cancel := context.WithTimeout(ctx, rateWait)
	defer cancel()
	for _, k := range keys {
		if r, ok := s.toss.UsdKrw(rctx, k.AppKey, k.AppSecret); ok {
			return &r, nil
		}
	}
	if r, ok := s.toss.LastUsdKrw(); ok {
		return &r, nil
	}
	return nil, nil
}

// Item is one received dividend. Amounts are in Currency; a null one is one Toss did not give.
type Item struct {
	ID        string  `json:"id"`
	PayDate   string  `json:"payDate"`
	StockCode string  `json:"stockCode"`
	StockName *string `json:"stockName"`
	Currency  string  `json:"currency"`
	// GrossAmount is before tax, NetAmount what was settled after it.
	GrossAmount *jv.Decimal `json:"grossAmount"`
	TaxAmount   *jv.Decimal `json:"taxAmount"`
	NetAmount   *jv.Decimal `json:"netAmount"`
	// Cancelled is a dividend that was cancelled, or the line that cancelled it; the summary
	// counts neither.
	Cancelled bool   `json:"cancelled"`
	KeyID     string `json:"keyId"`
}

// List is one page of received dividends, the newest paid first.
type List struct {
	Dividends  []Item  `json:"dividends"`
	NextCursor *string `json:"nextCursor"`
	HasNext    bool    `json:"hasNext"`
	Progress
}

// List gives a page of the user's dividends, of one stock when stockCode is not "". Without a
// cursor it starts at the newest and collects first like Summary; a cursor is the NextCursor of
// the page before, with the same stockCode.
func (s *Service) List(ctx context.Context, userID, stockCode, cursor string) (List, error) {
	if jv.HasControl(stockCode, false) || utf8.RuneCountInString(stockCode) > maxStockCode {
		return List{}, ErrQuery
	}
	var out List
	var after *Spot
	var err error
	if cursor == "" {
		if out.Progress, err = s.refresh(ctx, userID); err != nil {
			return List{}, err
		}
	} else if after, err = decodeSpot(cursor); err != nil {
		return List{}, err
	}
	rows, err := s.store.List(ctx, userID, stockCode, after, listLines+1)
	if err != nil {
		return List{}, err
	}
	if len(rows) > listLines {
		rows = rows[:listLines]
		last := rows[listLines-1]
		next := Spot{Day: last.PayDate, ID: last.ID}.encode()
		out.NextCursor, out.HasNext = &next, true
	}
	out.Dividends = make([]Item, 0, len(rows))
	for _, r := range rows {
		out.Dividends = append(out.Dividends, Item{ID: r.ID, PayDate: r.PayDate.Format(time.DateOnly), StockCode: r.StockCode,
			StockName: nameOf(r.StockCode, r.StockName), Currency: r.Currency, GrossAmount: r.Gross, TaxAmount: r.Tax, NetAmount: r.Net,
			Cancelled: r.Cancelled, KeyID: r.BrokerKeyID})
	}
	return out, nil
}

// nameOf is the stock's name, else its code, nil for a line without a stock.
func nameOf(code string, name *string) *string {
	if name != nil || code == "" {
		return name
	}
	return &code
}

func (p Spot) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(p.Day.Format(time.DateOnly) + "|" + p.ID))
}

func decodeSpot(s string) (*Spot, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrCursor
	}
	day, id, ok := strings.Cut(string(b), "|")
	d, err := time.Parse(time.DateOnly, day)
	if !ok || err != nil || len(id) != 26 || jv.HasControl(id, false) || !utf8.ValidString(id) {
		return nil, ErrCursor
	}
	return &Spot{Day: d, ID: id}, nil
}
