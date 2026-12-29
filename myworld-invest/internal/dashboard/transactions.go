package dashboard

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/logsafe"
)

// RecentTxs is how many trades a dashboard carries, and the page size of TxList.
const RecentTxs = broker.TxPageSize

// txItem is one broker transaction as the screens get it. A client that only knows trades
// leaves Type empty: BUY and SELL are told from TradeType, anything else is OTHER.
func txItem(key broker.Key, t broker.Transaction) Transaction {
	cur := broker.KRW
	if t.Currency != nil {
		cur = *t.Currency
	}
	typ, flow, exact := t.Type, t.Flow, t.QuantityExact
	if typ == "" {
		switch strings.ToUpper(t.TradeType) {
		case broker.TxBuy:
			typ, flow = broker.TxBuy, broker.FlowOut
		case broker.TxSell:
			typ, flow = broker.TxSell, broker.FlowIn
		default:
			typ = broker.TxOther
		}
		exact = jv.FromInt(t.Quantity).Ptr()
	}
	settles := strOrNil(t.SettlementDate)
	return Transaction{KeyID: key.ID, AccountNickname: accountName(key), TradeDate: t.TradeDate, StockCode: t.StockCode,
		StockName: t.StockName, TradeType: t.TradeType, Currency: cur, Quantity: jv.OrZero(exact), Price: t.Price, Amount: t.Amount,
		BrokerCode: key.BrokerCode, Type: typ, Flow: flow, QuantityExact: exact, Fee: t.Fee, Tax: t.Tax, NetAmount: t.NetAmount,
		SettlementDate: settles, Settled: !t.Pending, Cancelled: t.Cancelled, TransactionTime: strOrNil(t.TransactionTime),
		ExchangeRate: t.ExchangeRate}
}

func strOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// isTrade reports a buy or a sell. The dashboard carries those only, as it did before the other
// types were read: the screens that draw its list know no other. The rest is for TxList.
func isTrade(t Transaction) bool {
	return t.Type == broker.TxBuy || t.Type == broker.TxSell
}

// txBefore is the order of transactions on the screens: the ones not settled yet first, then the
// newest day first. Lines of one account that tie keep the order their broker gave.
func txBefore(a, b Transaction) bool {
	if a.Settled != b.Settled {
		return !a.Settled
	}
	return a.TradeDate > b.TradeDate
}

// StockNames finds the name of a stock by its code. The stock master is one.
type StockNames interface {
	// StockName gives the name, or false when the code is not known.
	StockName(ctx context.Context, code string) (string, bool, error)
}

// WithNames fills the stock name of transactions whose broker gave none (Toss gives the code
// only). Without it, and for a code it does not know, the code stands in as the name.
func (s *Service) WithNames(n StockNames) *Service {
	s.names = n
	return s
}

const (
	// nameFor is how long a name, or a code without one, is remembered.
	nameFor = 10 * time.Minute
	// namedMax is the number of remembered codes after which all are dropped.
	namedMax = 4096
)

// nameCache remembers what StockNames answered. The zero value is ready to use.
type nameCache struct {
	mu sync.Mutex
	m  map[string]namedStock
}

type namedStock struct {
	name  string
	until time.Time
}

func (c *nameCache) get(code string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, ok := c.m[code]
	if !ok || !time.Now().Before(n.until) {
		return "", false
	}
	return n.name, true
}

func (c *nameCache) put(code, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) >= namedMax {
		c.m = map[string]namedStock{}
	}
	c.m[code] = namedStock{name: name, until: time.Now().Add(nameFor)}
}

// heldNames is the names the brokers gave for the stocks held now, by code.
func heldNames(positions []Position) map[string]string {
	out := map[string]string{}
	for _, p := range positions {
		if !jv.BlankOrNil(p.StockName) {
			out[p.StockCode] = *p.StockName
		}
	}
	return out
}

// nameTxs gives every transaction with a stock a name: the one its broker gave, else the one a
// held position of that code has, else the stock master's, else the code. A line without a
// stock keeps a null name. A lookup that fails is logged and leaves the code.
func (s *Service) nameTxs(ctx context.Context, txs []Transaction, held map[string]string) {
	for i := range txs {
		t := &txs[i]
		if t.StockCode == "" || !jv.BlankOrNil(t.StockName) {
			continue
		}
		name := held[t.StockCode]
		if name == "" {
			name = s.stockName(ctx, t.StockCode)
		}
		t.StockName = &name
	}
}

func (s *Service) stockName(ctx context.Context, code string) string {
	if s.names == nil {
		return code
	}
	if name, ok := s.named.get(code); ok {
		return name
	}
	name, ok, err := s.names.StockName(ctx, code)
	if err != nil {
		slog.WarnContext(ctx, "[DashboardService] 종목 이름 조회 실패, 코드로 대신함", "error", logsafe.Error(err))
		return code
	}
	if !ok || jv.IsBlank(name) {
		name = code
	}
	s.named.put(code, name)
	return name
}

// Errors of GET /api/v1/invest/transactions.
var (
	ErrTxCursor = &response.Error{Status: http.StatusBadRequest, Code: "INV021",
		Detail: "거래내역을 이어서 불러올 수 없습니다. 처음부터 다시 불러와 주세요."}
	ErrTxFilter = &response.Error{Status: http.StatusBadRequest, Code: "INV022",
		Detail: "거래내역 조회 조건이 올바르지 않습니다. 유형과 날짜(yyyy-MM-dd)를 확인해 주세요."}
)

// errTxBroker is INV023: a broker did not give its page. Detail is the text of the broker
// failure, the same the dashboard shows for a failed account. A rate limit and a broker that is
// down are 503 (try again), anything else 502.
func errTxBroker(err error) error {
	status, detail := http.StatusBadGateway, reasonMessages[ReasonAPIFailed]
	if msg := broker.UserMessage(err); msg != "" {
		detail = msg
	}
	var api *broker.APIError
	if errors.As(err, &api) && (api.Kind == broker.FailLimited || api.Kind == broker.FailUnavailable) {
		status = http.StatusServiceUnavailable
	}
	return &response.Error{Status: status, Code: "INV023", Detail: detail}
}

// TxFilter narrows a transaction list. Types are broker.Tx values (none: all), From and To are
// settlement dates (yyyy-MM-dd, "" for no bound).
type TxFilter struct {
	Types    []string
	From, To string
}

// valid reports a filter the brokers can take: known types but OTHER, real dates, From not
// after To.
func (f TxFilter) valid() bool {
	for _, t := range f.Types {
		if !broker.TxFilterable(t) {
			return false
		}
	}
	for _, d := range []string{f.From, f.To} {
		if d == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return false
		}
	}
	return f.From == "" || f.To == "" || f.From <= f.To
}

// TxList is one page of a user's transactions over all accounts. NextCursor asks for the page
// after it; it is null on the last page. A page can have fewer than RecentTxs lines, or none,
// and still have a next one: HasNext says whether to go on. FailedBrokers lists the accounts this
// list goes without because their broker did not give their newest lines. Only a page asked
// without a cursor has any, and the pages after it go without the same accounts.
type TxList struct {
	Transactions  []Transaction  `json:"transactions"`
	NextCursor    *string        `json:"nextCursor"`
	HasNext       bool           `json:"hasNext"`
	FailedBrokers []FailedBroker `json:"failedBrokers"`
}

// txCursor is what a NextCursor holds: the filter of the list and, for every account that has
// more, where its next line is. It names keys by id and carries the broker's own cursor as it
// came; it holds no app key, secret or account number. It is not signed: every spot is checked
// against the keys of the user who sends it, so a cursor only ever reads that user's accounts.
type txCursor struct {
	Types []string `json:"t,omitempty"`
	From  string   `json:"f,omitempty"`
	To    string   `json:"o,omitempty"`
	Spots []txSpot `json:"a"`
}

// txSpot is where the next line of one account is: Skip lines into the page the broker gives
// for Cursor ("" for its first page).
type txSpot struct {
	Key    string `json:"k"`
	Cursor string `json:"c,omitempty"`
	Skip   int    `json:"s,omitempty"`
}

// cursorMax is the longest cursor read. A broker cursor is short; this is room for many accounts.
const cursorMax = 8 << 10

func (c txCursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (txCursor, error) {
	var c txCursor
	if len(s) > cursorMax {
		return c, ErrTxCursor
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || json.Unmarshal(b, &c) != nil || len(c.Spots) == 0 {
		return c, ErrTxCursor
	}
	for _, sp := range c.Spots {
		if sp.Key == "" || sp.Skip < 0 {
			return c, ErrTxCursor
		}
	}
	if !(TxFilter{Types: c.Types, From: c.From, To: c.To}).valid() {
		return c, ErrTxCursor
	}
	return c, nil
}

// txExtraPages is how many pages beyond one per account a single list may read from the brokers.
const txExtraPages = 2

// txListMax is how long a list may read from the brokers in all, from its first read. One read of
// one account has onScreen.max, or what is left of this when that is less.
const txListMax = 20 * time.Second

// txSource is one account while a list is put together.
type txSource struct {
	key  broker.Key
	spot txSpot
	/* the page of spot once loaded, and how far into it the list has come */
	loaded bool
	items  []broker.Transaction
	at     int
	next   string
	done   bool
	/* why the broker did not give the page of spot; nil when loading ended any other way */
	unread error
}

// Transactions is one page of the user's transactions, RecentTxs lines at most, over every
// account: the lines not settled yet first, then the newest first, each account in the order its
// broker gives. Without a cursor it starts at the newest line with filter; with the NextCursor of
// an earlier page it goes on from there, with the filter that page had (filter is not read).
// Every page is read from the brokers as it is asked for, through their rate limits. Toss gives
// pages and takes the filter itself; the trades of a client without pages are filtered here.
// A cursor that does not read, or that names a key the user does not have (any more), is
// ErrTxCursor, and so is one Toss no longer takes: the screen starts again from the first page.
//
// An account whose very first read fails at its broker is left out of the whole list and named in
// FailedBrokers: let in later, its newest lines would come under older ones. When every account
// fails so, the list is INV023 with the failure of the first one. With a cursor no account is left
// out: when a first read fails the page is ErrTxCursor if any of them was that, else INV023 with the
// failure of the first account that failed, and the same cursor can be sent again.
//
// An account that fails after its first read stays in: the page ends at the lines picked until then,
// which can be none, and its cursor asks for the spot that failed. That spot is further down than
// where the page began, so failures in a row give one page without lines at most, then INV023.
//
// A read that runs out of time (onScreen.max for one, txListMax for all of a list) is such a failure
// of its broker; a request that ends is not, and ends every read under way. How long an account took
// here is not told to the dashboard (lateKeys).
//
// One user reads txAtOnce lists at a time; a request that waited txWaitMax in all is ErrTxBusy. A
// page that was read is answered again for txKeepFor to the same user asking the same filter and
// cursor, without a call to the brokers, unless it has FailedBrokers. The same request sent again
// while its page is being read waits for that read; KeysChanged drops what is kept. The
// slices of a TxList are shared between those answers and must not be changed.
func (s *Service) Transactions(ctx context.Context, userID string, filter TxFilter, cursor string) (TxList, error) {
	return s.txs.do(ctx, userID, txKeyOf(filter, cursor), func() (TxList, error) {
		return s.transactions(ctx, userID, filter, cursor)
	})
}

func (s *Service) transactions(ctx context.Context, userID string, filter TxFilter, cursor string) (TxList, error) {
	keys, _, err := s.keys.Decrypted(ctx, userID)
	if err != nil {
		return TxList{}, err
	}
	var sources []*txSource
	if cursor == "" {
		if !filter.valid() {
			return TxList{}, ErrTxFilter
		}
		for _, k := range keys {
			sources = append(sources, &txSource{key: k, spot: txSpot{Key: k.ID}})
		}
	} else {
		c, err := decodeCursor(cursor)
		if err != nil {
			return TxList{}, err
		}
		filter = TxFilter{Types: c.Types, From: c.From, To: c.To}
		for _, sp := range c.Spots {
			i := slices.IndexFunc(keys, func(k broker.Key) bool { return k.ID == sp.Key })
			if i < 0 || slices.ContainsFunc(sources, func(x *txSource) bool { return x.key.ID == sp.Key }) {
				return TxList{}, ErrTxCursor
			}
			sources = append(sources, &txSource{key: keys[i], spot: sp})
		}
	}

	out, fails := []Transaction{}, []FailedBroker{}
	/* reads ends with ctx or when the time of the list is up: ctx.Err tells the two apart */
	reads, cancel := context.WithTimeout(ctx, txListMax)
	defer cancel()
	/* No line can be picked before the page every account stands at is there, so these are read at the
	   same time, and looked at in the order of the accounts. */
	errs := make([]error, len(sources))
	var asking sync.WaitGroup
	for i, src := range sources {
		asking.Go(func() { errs[i] = s.loadTxs(reads, src, filter) })
	}
	asking.Wait()
	if err := ctx.Err(); err != nil {
		return TxList{}, err
	}
	/* before any other failure: asking again does not help against this one */
	if slices.Contains(errs, error(ErrTxCursor)) {
		return TxList{}, ErrTxCursor
	}
	var firstErr error
	var read []*txSource
	for i, src := range sources {
		err := errs[i]
		if err == nil {
			read = append(read, src)
			continue
		}
		/* only a new list can go without an account */
		if cursor != "" || src.unread == nil {
			return TxList{}, err
		}
		fails = append(fails, apiFailed(src.key, src.unread))
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil && len(read) == 0 {
		return TxList{}, firstErr
	}
	sources = read
	budget := txExtraPages
fill:
	for len(out) < RecentTxs {
		/* every account that has more needs its next line at hand before one is picked */
		for _, src := range sources {
			for !src.done && src.at >= len(src.items) {
				if src.next == "" {
					src.done = true
					break
				}
				src.spot, src.loaded = txSpot{Key: src.key.ID, Cursor: src.next}, false
				if budget == 0 {
					break fill
				}
				budget--
				if err := s.loadTxs(reads, src, filter); err != nil {
					if ended := ctx.Err(); ended != nil {
						return TxList{}, ended
					}
					/* The spot that failed stays in the cursor. It is past the page this request began
					   at, so a page without lines is progress too, and the next request, which begins
					   at that spot, is INV023 if it fails again. */
					if src.unread != nil {
						break fill
					}
					return TxList{}, err
				}
			}
		}
		var first *txSource
		var head Transaction
		for _, src := range sources {
			if src.done {
				continue
			}
			if t := txItem(src.key, src.items[src.at]); first == nil || txBefore(t, head) {
				first, head = src, t
			}
		}
		if first == nil {
			break
		}
		out = append(out, head)
		first.at++
	}

	next := txCursor{Types: filter.Types, From: filter.From, To: filter.To}
	for _, src := range sources {
		switch {
		case src.done:
		case !src.loaded:
			next.Spots = append(next.Spots, src.spot)
		case src.at < len(src.items):
			next.Spots = append(next.Spots, txSpot{Key: src.key.ID, Cursor: src.spot.Cursor, Skip: src.at})
		case src.next != "":
			next.Spots = append(next.Spots, txSpot{Key: src.key.ID, Cursor: src.next})
		}
	}
	s.nameTxs(ctx, out, nil)
	list := TxList{Transactions: out, HasNext: len(next.Spots) > 0, FailedBrokers: fails}
	if list.HasNext {
		c := next.encode()
		list.NextCursor = &c
	}
	return list, nil
}

// errTxLate is a broker that did not give its page in time, for a client that does not say so itself
// and for a read there was no time left for.
var errTxLate = &broker.APIError{Kind: broker.FailUnavailable, Detail: "시간 초과"}

// loadTxs reads the page of src.spot from the account's broker within onScreen.max and stands src at
// spot.Skip. When the broker did not give it the error is INV023 and src.unread is the failure
// behind it. Once ctx is over the broker is not asked.
func (s *Service) loadTxs(ctx context.Context, src *txSource, filter TxFilter) error {
	code := src.key.BrokerCode
	client, err := s.clients.Get(&code)
	if err != nil {
		return err
	}
	notGiven := func(err error) error {
		if errors.Is(err, context.DeadlineExceeded) {
			err = errTxLate
		}
		src.unread = err
		return errTxBroker(err)
	}
	if err := ctx.Err(); err != nil {
		return notGiven(err)
	}
	ctx, cancel := context.WithTimeout(ctx, onScreen.max)
	defer cancel()
	k := src.key
	var page broker.TxPage
	if pager, ok := client.(broker.TxPager); ok {
		page, err = pager.FetchTransactionPage(ctx, k.AppKey, k.AppSecret, k.AccountNo,
			broker.TxQuery{Types: filter.Types, From: filter.From, To: filter.To, Cursor: src.spot.Cursor, Limit: RecentTxs})
		if err != nil {
			/* Toss answers 400 to a cursor it does not take (any more) */
			var api *broker.APIError
			if src.spot.Cursor != "" && errors.As(err, &api) && api.Status == http.StatusBadRequest {
				return ErrTxCursor
			}
			return notGiven(err)
		}
	} else {
		if src.spot.Cursor != "" {
			return ErrTxCursor
		}
		all, err := client.FetchTransactions(ctx, k.AppKey, k.AppSecret, k.AccountNo)
		if err != nil {
			return notGiven(err)
		}
		for _, t := range all {
			if filter.takes(txItem(k, t)) {
				page.Items = append(page.Items, t)
			}
		}
	}
	src.loaded, src.items, src.next = true, page.Items, page.Next
	src.at = min(src.spot.Skip, len(page.Items))
	return nil
}

// takes applies the filter to a line of a broker that cannot filter itself. Such a broker gives
// no settlement date, so the dates are compared with the trade date.
func (f TxFilter) takes(t Transaction) bool {
	if len(f.Types) > 0 && !slices.Contains(f.Types, t.Type) {
		return false
	}
	return (f.From == "" || t.TradeDate >= f.From) && (f.To == "" || t.TradeDate <= f.To)
}

// TxHandler serves GET /api/v1/invest/transactions.
type TxHandler struct {
	svc *Service
}

func NewTxHandler(svc *Service) *TxHandler { return &TxHandler{svc: svc} }

func (h *TxHandler) Routes(r chi.Router) {
	r.With(authheader.RequireUser).Get("/api/v1/invest/transactions", h.list)
}

// list reads cursor, or for a first page types (comma separated broker.Tx values but OTHER),
// from and to (settlement dates, yyyy-MM-dd). With a cursor the other three are not read: the
// cursor carries the filter of its list.
func (h *TxHandler) list(w http.ResponseWriter, r *http.Request) {
	userID := authheader.From(r.Context()).ID
	q := r.URL.Query()
	filter := TxFilter{From: strings.TrimSpace(q.Get("from")), To: strings.TrimSpace(q.Get("to"))}
	for _, t := range strings.Split(q.Get("types"), ",") {
		if t = strings.ToUpper(strings.TrimSpace(t)); t != "" && !slices.Contains(filter.Types, t) {
			filter.Types = append(filter.Types, t)
		}
	}
	slog.InfoContext(r.Context(), "[TransactionController] 거래내역 조회", "userId", userID, "more", q.Get("cursor") != "")
	out, err := h.svc.Transactions(r.Context(), userID, filter, q.Get("cursor"))
	if errors.Is(err, ErrTxBusy) {
		w.Header().Set("Retry-After", strconv.Itoa(int(txWaitMax.Seconds())))
	}
	httpx.Reply(w, r, out, err)
}
