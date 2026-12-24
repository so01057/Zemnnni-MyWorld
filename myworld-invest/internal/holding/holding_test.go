package holding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/so01057/Zemnnni-MyWorld/go-common/authheader"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

/* Every user, code, name, price and amount below is made up. */

const (
	alice = "01TESTUSERALICE00000000000"
	bob   = "01TESTUSERBOB0000000000000"
)

// memStore is inv_manual_holding in memory, with its partial unique index and row limit.
type memStore struct {
	mu   sync.Mutex
	rows []Row
}

func (m *memStore) clash(x Row) bool {
	for _, r := range m.rows {
		if r.ID != x.ID && r.UseYn == "Y" && r.UserID == x.UserID && r.AccountLabel == x.AccountLabel && r.StockCode == x.StockCode {
			return true
		}
	}
	return false
}

func (m *memStore) Active(_ context.Context, userID string) ([]Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Row
	for _, r := range m.rows {
		if r.UserID == userID && r.UseYn == "Y" {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memStore) Find(_ context.Context, id string) (*Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, nil
}

func (m *memStore) Insert(_ context.Context, x Row, limit int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clash(x) {
		return false, errDuplicate
	}
	inUse := 0
	for _, r := range m.rows {
		if r.UserID == x.UserID && r.UseYn == "Y" {
			inUse++
		}
	}
	if inUse >= limit {
		return false, nil
	}
	m.rows = append(m.rows, x)
	return true, nil
}

func (m *memStore) Update(_ context.Context, x Row) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clash(x) {
		return errDuplicate
	}
	for i, r := range m.rows {
		if r.ID == x.ID && r.UseYn == "Y" {
			m.rows[i] = x
		}
	}
	return nil
}

func (m *memStore) Retire(_ context.Context, id, modifier string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.rows {
		if r.ID == id {
			m.rows[i].UseYn, m.rows[i].Modifier, m.rows[i].ModifyDt = "N", &modifier, &now
		}
	}
	return nil
}

// masters is a stock master of made-up stocks: two KR, two US and one no longer in use.
type masters struct{ err error }

func ptr(s string) *string { return &s }

func (m masters) Find(_ context.Context, code string) (*stock.Master, error) {
	if m.err != nil {
		return nil, m.err
	}
	switch code {
	case "000001", "000002":
		return &stock.Master{StockCode: code, NameKr: ptr("가짜전자" + code[5:]), Market: ptr("KOSPI"), Country: ptr("KR"), UseYn: "Y"}, nil
	case "TESTA", "TESTB":
		return &stock.Master{StockCode: code, NameEn: ptr("Fake " + code), Market: ptr("NASDAQ"), Country: ptr("US"), UseYn: "Y"}, nil
	case "000009":
		return &stock.Master{StockCode: code, NameKr: ptr("상장폐지"), Country: ptr("KR"), UseYn: "N"}, nil
	}
	if strings.HasPrefix(code, "BULK") {
		return &stock.Master{StockCode: code, NameEn: ptr(code), Country: ptr("US"), UseYn: "Y"}, nil
	}
	return nil, nil
}

// quotes answers from a table and counts calls and how many ran at once.
type quotes struct {
	mu      sync.Mutex
	prices  map[string]string
	calls   map[string]int
	running atomic.Int32
	peak    atomic.Int32
	hold    time.Duration
	err     error
}

func (q *quotes) Quote(ctx context.Context, code string) (stock.Quote, error) {
	now := q.running.Add(1)
	defer q.running.Add(-1)
	for {
		peak := q.peak.Load()
		if now <= peak || q.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	if q.hold > 0 {
		select {
		case <-time.After(q.hold):
		case <-ctx.Done():
		}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.calls == nil {
		q.calls = map[string]int{}
	}
	q.calls[code]++
	if q.err != nil {
		return stock.Quote{}, q.err
	}
	out := stock.Quote{StockCode: code, Currency: "USD"}
	if stock.CountryOf(code) == "KR" {
		out.Currency = "KRW"
	}
	if p, ok := q.prices[code]; ok {
		d := dec(p)
		out.CurrentPrice = &d
	}
	return out, nil
}

func (q *quotes) count(code string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.calls[code]
}

func dec(s string) jv.Decimal {
	d, err := jv.Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

func in(label, code, quantity, avg string) Input {
	q, p := dec(quantity), dec(avg)
	return Input{AccountLabel: &label, StockCode: &code, Quantity: &q, AvgPrice: &p}
}

func newService(q *quotes) (*Service, *memStore) {
	store := &memStore{}
	return NewService(store, masters{}, q), store
}

func problem(t *testing.T, err error) *response.Error {
	t.Helper()
	var e *response.Error
	if !errors.As(err, &e) {
		t.Fatalf("want a response.Error, got %v", err)
	}
	return e
}

func TestCreateListUpdateDelete(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})

	memo := "  연금 계좌  "
	first := in(" 키움 ", " 000001 ", "10", "70000.50")
	first.Memo = &memo
	a, err := svc.Create(ctx, alice, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 26 || a.AccountLabel != "키움" || a.StockCode != "000001" || *a.StockName != "가짜전자1" || *a.Market != "KOSPI" ||
		a.Currency != "KRW" || a.Quantity != 10 || a.AvgPrice.String() != "70000.5" || *a.Memo != "연금 계좌" {
		t.Fatalf("created = %+v", a)
	}
	row := store.rows[0]
	if row.UserID != alice || row.UseYn != "Y" || *row.Creator != alice || row.ModifyDt != nil || row.CreateDt.IsZero() {
		t.Fatalf("row = %+v", row)
	}
	b, err := svc.Create(ctx, alice, in("키움", "TESTA", "3", "120.1234"))
	if err != nil || b.Currency != "USD" || *b.StockName != "Fake TESTA" || b.Memo != nil {
		t.Fatalf("err=%v created = %+v", err, b)
	}
	if _, err := svc.Create(ctx, bob, in("키움", "000001", "1", "1")); err != nil {
		t.Fatalf("another user may hold the same label and stock: %v", err)
	}

	list, err := svc.List(ctx, alice)
	if err != nil || len(list) != 2 || list[0].ID != a.ID || list[1].ID != b.ID {
		t.Fatalf("err=%v list = %+v", err, list)
	}
	raw, _ := json.Marshal(list[0])
	if string(raw) != `{"id":"`+a.ID+`","accountLabel":"키움","stockCode":"000001","stockName":"가짜전자1","market":"KOSPI",`+
		`"currency":"KRW","quantity":10,"avgPrice":70000.5,"memo":"연금 계좌"}` {
		t.Fatalf("json = %s", raw)
	}
	if empty, err := svc.List(ctx, "01TESTUSERNOBODY0000000000"); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("err=%v list of nobody = %v", err, empty)
	}

	changed, err := svc.Update(ctx, alice, a.ID, in("미래", "000002", "25", "1e3"))
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID != a.ID || changed.AccountLabel != "미래" || changed.StockCode != "000002" || changed.Quantity != 25 ||
		changed.AvgPrice.String() != "1000" || changed.Memo != nil {
		t.Fatalf("updated = %+v", changed)
	}
	row = store.rows[0]
	if row.UserID != alice || *row.Creator != alice || *row.Modifier != alice || row.ModifyDt == nil || row.UseYn != "Y" {
		t.Fatalf("row = %+v", row)
	}

	if err := svc.Delete(ctx, alice, a.ID); err != nil {
		t.Fatal(err)
	}
	if store.rows[0].UseYn != "N" || len(store.rows) != 3 {
		t.Fatalf("delete keeps the row with use_yn N: %+v", store.rows[0])
	}
	if list, _ := svc.List(ctx, alice); len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("list after delete = %+v", list)
	}
}

func TestOnlyTheOwnerMayChangeARow(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	mine, err := svc.Create(ctx, alice, in("키움", "000001", "10", "1000"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Update(ctx, bob, mine.ID, in("키움", "000001", "99", "1")); err != httpx.ErrManualHoldingForbidden {
		t.Fatalf("update by another user = %v", err)
	}
	if err := svc.Delete(ctx, bob, mine.ID); err != httpx.ErrManualHoldingForbidden {
		t.Fatalf("delete by another user = %v", err)
	}
	if e := problem(t, httpx.ErrManualHoldingForbidden); e.Status != 403 {
		t.Fatalf("status = %d", e.Status)
	}
	if r := store.rows[0]; r.Quantity != 10 || r.UseYn != "Y" || r.UserID != alice {
		t.Fatalf("row changed: %+v", r)
	}
	if list, _ := svc.List(ctx, bob); len(list) != 0 {
		t.Fatalf("bob sees %+v", list)
	}

	missing := "01TESTROWMISSING0000000000"
	if _, err := svc.Update(ctx, alice, missing, in("키움", "000001", "1", "1")); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("update of a missing row = %v", err)
	}
	if err := svc.Delete(ctx, alice, missing); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("delete of a missing row = %v", err)
	}
	if e := problem(t, httpx.ErrManualHoldingNotFound); e.Status != 404 {
		t.Fatalf("status = %d", e.Status)
	}

	/* a deleted row is gone for its owner and for everyone else alike */
	if err := svc.Delete(ctx, alice, mine.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, alice, mine.ID); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("second delete = %v", err)
	}
	if _, err := svc.Update(ctx, bob, mine.ID, in("키움", "000001", "1", "1")); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("update of a deleted row = %v", err)
	}
}

func TestValidationAnswersFieldByField(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})

	e := problem(t, func() error { _, err := svc.Create(ctx, alice, Input{}); return err }())
	if e.Status != 400 || e.Code != "COMMON400" || len(e.Fields) != 4 {
		t.Fatalf("empty body = %+v", e)
	}
	for _, f := range []string{"accountLabel", "stockCode", "quantity", "avgPrice"} {
		if e.Fields[f] == "" {
			t.Errorf("%s missing in %v", f, e.Fields)
		}
	}

	long := strings.Repeat("가", 21)
	memo := strings.Repeat("메", 101)
	for name, c := range map[string]struct {
		in    Input
		field string
	}{
		"blank label":        {in("   ", "000001", "1", "1"), "accountLabel"},
		"label of 21":        {in(long, "000001", "1", "1"), "accountLabel"},
		"blank stock":        {in("키움", " ", "1", "1"), "stockCode"},
		"unknown stock":      {in("키움", "999999", "1", "1"), "stockCode"},
		"stock out of use":   {in("키움", "000009", "1", "1"), "stockCode"},
		"zero quantity":      {in("키움", "000001", "0", "1"), "quantity"},
		"negative quantity":  {in("키움", "000001", "-3", "1"), "quantity"},
		"fraction quantity":  {in("키움", "000001", "1.5", "1"), "quantity"},
		"huge quantity":      {in("키움", "000001", "1000000001", "1"), "quantity"},
		"absurd quantity":    {in("키움", "000001", "1e999999999", "1"), "quantity"},
		"zero price":         {in("키움", "000001", "1", "0"), "avgPrice"},
		"negative price":     {in("키움", "000001", "1", "-0.01"), "avgPrice"},
		"nine decimals":      {in("키움", "000001", "1", "1.123456789"), "avgPrice"},
		"a trillion":         {in("키움", "000001", "1", "1000000000000"), "avgPrice"},
		"absurd price":       {in("키움", "000001", "1", "1e-999999999"), "avgPrice"},
		"memo of 101":        {Input{AccountLabel: ptr("키움"), StockCode: ptr("000001"), Quantity: in("", "", "1", "1").Quantity, AvgPrice: in("", "", "1", "1").AvgPrice, Memo: &memo}, "memo"},
		"both numbers wrong": {in("키움", "000001", "0", "0"), "quantity"},
	} {
		_, err := svc.Create(ctx, alice, c.in)
		e := problem(t, err)
		if e.Status != 400 || e.Fields[c.field] == "" {
			t.Errorf("%s: %+v", name, e)
		}
	}
	if len(store.rows) != 0 {
		t.Fatalf("an invalid row was written: %+v", store.rows)
	}

	/* the edges that are fine */
	edge := in(strings.Repeat("가", 20), "000001", "1000000000", "999999999999.12345678")
	edgeMemo := strings.Repeat("메", 100)
	edge.Memo = &edgeMemo
	if _, err := svc.Create(ctx, alice, edge); err != nil {
		t.Fatalf("edge values: %v", err)
	}
	if got, err := svc.Create(ctx, alice, in("키움", "000001", "3.0", "0.00000001")); err != nil || got.Quantity != 3 ||
		got.AvgPrice.PlainString() != "0.00000001" {
		t.Fatalf("err=%v got = %+v", err, got)
	}

	/* an update is checked the same way and leaves the row alone */
	mine, _ := svc.List(ctx, alice)
	_, err := svc.Update(ctx, alice, mine[0].ID, in("키움", "999999", "0", "1"))
	if e := problem(t, err); e.Fields["quantity"] == "" || store.rows[0].Quantity != 1000000000 {
		t.Fatalf("update = %+v row = %+v", e, store.rows[0])
	}

	broken := NewService(&memStore{}, masters{err: errors.New("db down")}, &quotes{})
	if _, err := broken.Create(ctx, alice, in("키움", "000001", "1", "1")); err == nil || errors.As(err, new(*response.Error)) {
		t.Fatalf("a master that cannot be read is a server error, got %v", err)
	}
}

func TestSameLabelAndStockTwiceIsAConflict(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(&quotes{})
	first, err := svc.Create(ctx, alice, in("키움", "000001", "10", "1000"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, alice, in(" 키움 ", "000001", "5", "2000")); err != httpx.ErrManualHoldingDuplicate {
		t.Fatalf("duplicate = %v", err)
	}
	if e := problem(t, httpx.ErrManualHoldingDuplicate); e.Status != 409 {
		t.Fatalf("status = %d", e.Status)
	}
	other, err := svc.Create(ctx, alice, in("연금", "000001", "5", "2000"))
	if err != nil {
		t.Fatalf("the same stock under another label: %v", err)
	}
	if _, err := svc.Update(ctx, alice, other.ID, in("키움", "000001", "5", "2000")); err != httpx.ErrManualHoldingDuplicate {
		t.Fatalf("update into a duplicate = %v", err)
	}
	if _, err := svc.Update(ctx, alice, first.ID, in("키움", "000001", "11", "1000")); err != nil {
		t.Fatalf("a row does not clash with itself: %v", err)
	}
	/* once deleted, the same label and stock can be written again */
	if err := svc.Delete(ctx, alice, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, alice, in("키움", "000001", "7", "900")); err != nil {
		t.Fatalf("re-create after delete: %v", err)
	}
}

func TestUserMayKeep200Rows(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	var last Item
	for i := range MaxRows {
		var err error
		if last, err = svc.Create(ctx, alice, in("묶음", fmt.Sprintf("BULK%03d", i), "1", "1")); err != nil {
			t.Fatalf("row %d: %v", i, err)
		}
	}
	if _, err := svc.Create(ctx, alice, in("묶음", "TESTA", "1", "1")); err != httpx.ErrManualHoldingLimit {
		t.Fatalf("row 201 = %v", err)
	}
	if len(store.rows) != MaxRows {
		t.Fatalf("%d rows", len(store.rows))
	}
	if _, err := svc.Create(ctx, bob, in("묶음", "TESTA", "1", "1")); err != nil {
		t.Fatalf("the limit is per user: %v", err)
	}
	/* a deleted row frees its place */
	if err := svc.Delete(ctx, alice, last.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, alice, in("묶음", "TESTA", "1", "1")); err != nil {
		t.Fatalf("after a delete: %v", err)
	}
}

func TestPositionsCarryQuotesAndTheirCurrency(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"000001": "1500", "TESTA": "120.25"}}
	svc, _ := newService(q)
	if out, err := svc.Positions(ctx, alice); err != nil || len(out) != 0 || len(q.calls) != 0 {
		t.Fatalf("no rows ask no quote: err=%v out=%v calls=%v", err, out, q.calls)
	}
	for _, x := range []Input{in("키움", "000001", "10", "1000"), in("키움", "000002", "4", "2500"),
		in("해외", "TESTA", "3", "100.5"), in("해외", "TESTB", "1", "10"), in("연금", "000001", "5", "900")} {
		if _, err := svc.Create(ctx, alice, x); err != nil {
			t.Fatal(err)
		}
	}
	out, err := svc.Positions(ctx, alice)
	if err != nil || len(out) != 5 {
		t.Fatalf("err=%v out=%+v", err, out)
	}
	first := out[0]
	if first.AccountLabel != "키움" || first.StockCode != "000001" || *first.StockName != "가짜전자1" || *first.Market != "KOSPI" ||
		first.Currency != "KRW" || first.Quantity != 10 || first.AvgPrice.String() != "1000" || first.CurrentPrice.String() != "1500" {
		t.Fatalf("first = %+v", first)
	}
	if out[1].CurrentPrice != nil || out[1].Currency != "KRW" {
		t.Fatalf("a stock without a price = %+v", out[1])
	}
	if out[2].Currency != "USD" || out[2].CurrentPrice.String() != "120.25" || out[3].Currency != "USD" || out[3].CurrentPrice != nil {
		t.Fatalf("foreign = %+v %+v", out[2], out[3])
	}
	/* the stock held under two labels is asked once */
	if q.count("000001") != 1 || q.count("TESTA") != 1 {
		t.Fatalf("calls = %v", q.calls)
	}
	if others, _ := svc.Positions(ctx, bob); len(others) != 0 {
		t.Fatalf("bob gets %+v", others)
	}
}

func TestPricesAreKeptTenSecondsPerStock(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"000001": "1500"}}
	p := NewPrices(q)
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }

	codes := []string{"000001", "000002", "000001"}
	got := p.Get(ctx, codes)
	if got["000001"].Current.String() != "1500" || got["000001"].Currency != "KRW" || got["000002"].Current != nil {
		t.Fatalf("got = %+v", got)
	}
	now = now.Add(9 * time.Second)
	p.Get(ctx, codes)
	if q.count("000001") != 1 || q.count("000002") != 1 {
		t.Fatalf("within 10s, a missing price included: calls = %v", q.calls)
	}
	now = now.Add(time.Second)
	q.prices["000001"] = "1600"
	if got = p.Get(ctx, codes); got["000001"].Current.String() != "1600" || q.count("000001") != 2 || q.count("000002") != 2 {
		t.Fatalf("after 10s: got = %+v calls = %v", got, q.calls)
	}

	/* a quote that fails or is not above zero is a missing price, not an error */
	failing := NewPrices(&quotes{err: errors.New("lookup failed")})
	if got := failing.Get(ctx, []string{"000001"}); got["000001"].Current != nil {
		t.Fatalf("failing = %+v", got)
	}
	zero := NewPrices(&quotes{prices: map[string]string{"000001": "0"}})
	if got := zero.Get(ctx, []string{"000001"}); got["000001"].Current != nil {
		t.Fatalf("zero = %+v", got)
	}

	/* a caller who went away leaves nothing behind for the next one */
	gone, cancel := context.WithCancel(ctx)
	cancel()
	q2 := &quotes{prices: map[string]string{"000001": "1500"}}
	p2 := NewPrices(q2)
	p2.Get(gone, []string{"000001"})
	if got := p2.Get(ctx, []string{"000001"}); got["000001"].Current == nil {
		t.Fatalf("after a cancelled call = %+v", got)
	}
}

func TestPricesAskAFewQuotesAtATime(t *testing.T) {
	q := &quotes{prices: map[string]string{}, hold: 20 * time.Millisecond}
	var codes []string
	for i := range 30 {
		code := fmt.Sprintf("BULK%03d", i)
		codes = append(codes, code)
		q.prices[code] = "10"
	}
	p := NewPrices(q)
	/* two users at once share the same few slots */
	var wg sync.WaitGroup
	for _, part := range [][]string{codes[:15], codes[15:]} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := p.Get(context.Background(), part); len(got) != 15 || got[part[0]].Current == nil {
				t.Errorf("got = %+v", got)
			}
		}()
	}
	wg.Wait()
	if peak := q.peak.Load(); peak > priceWorkers || peak < 2 {
		t.Fatalf("%d quotes ran at once, want 2..%d", peak, priceWorkers)
	}
}

func TestRoutesNeedAUserAndAnswerFieldErrors(t *testing.T) {
	svc, _ := newService(&quotes{})
	r := chi.NewRouter()
	r.Use(authheader.Optional)
	NewHandler(svc).Routes(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	call := func(user, method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if user != "" {
			req.Header.Set(authheader.HeaderUserID, user)
			req.Header.Set(authheader.HeaderUserRole, "USER")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	const base = "/api/v1/invest/manual-holdings"
	for _, c := range []struct{ method, path string }{{"GET", base}, {"POST", base}, {"PUT", base + "/x"}, {"DELETE", base + "/x"}} {
		if status, body := call("", c.method, c.path, `{}`); status != 401 || !strings.Contains(body, `"code":"COMMON401"`) {
			t.Errorf("%s %s without a user = %d %s", c.method, c.path, status, body)
		}
	}

	status, body := call(alice, "POST", base, `{"accountLabel":"키움","stockCode":"000001","quantity":"10","avgPrice":70000.5,"memo":null}`)
	if status != 200 || !strings.Contains(body, `"success":true`) || !strings.Contains(body, `"quantity":10,"avgPrice":70000.5,"memo":null`) {
		t.Fatalf("create = %d %s", status, body)
	}
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.Data.ID == "" {
		t.Fatalf("id in %s", body)
	}
	id := created.Data.ID

	status, body = call(alice, "POST", base, `{"accountLabel":"","stockCode":"000001","quantity":1.5,"avgPrice":"abc"}`)
	if status != 400 || !strings.Contains(body, "요청 본문을 읽을 수 없습니다.") {
		t.Fatalf("a price that is not a number = %d %s", status, body)
	}
	status, body = call(alice, "POST", base, `{"accountLabel":"","stockCode":"000001","quantity":1.5,"avgPrice":-1}`)
	var p struct {
		Code   string            `json:"code"`
		Status int               `json:"status"`
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(body), &p); err != nil || status != 400 || p.Code != "COMMON400" || len(p.Errors) != 3 ||
		p.Errors["accountLabel"] == "" || p.Errors["quantity"] == "" || p.Errors["avgPrice"] == "" {
		t.Fatalf("field errors = %d %s", status, body)
	}
	if status, body = call(alice, "POST", base, `{"accountLabel":{}}`); status != 400 || !strings.Contains(body, "요청 본문을 읽을 수 없습니다.") {
		t.Fatalf("wrong type = %d %s", status, body)
	}
	if status, body = call(alice, "POST", base, `{"accountLabel":"키움","stockCode":"000001","quantity":1,"avgPrice":1}`); status != 409 ||
		!strings.Contains(body, `"code":"INV013"`) {
		t.Fatalf("duplicate = %d %s", status, body)
	}

	if status, body = call(bob, "PUT", base+"/"+id, `{"accountLabel":"키움","stockCode":"000001","quantity":1,"avgPrice":1}`); status != 403 ||
		!strings.Contains(body, `"code":"INV012"`) {
		t.Fatalf("put by another user = %d %s", status, body)
	}
	if status, body = call(bob, "DELETE", base+"/"+id, ""); status != 403 {
		t.Fatalf("delete by another user = %d %s", status, body)
	}
	if status, body = call(bob, "GET", base, ""); status != 200 || !strings.Contains(body, `"data":[]`) {
		t.Fatalf("list of another user = %d %s", status, body)
	}
	if status, body = call(alice, "PUT", base+"/01TESTROWMISSING0000000000", `{}`); status != 404 || !strings.Contains(body, `"code":"INV011"`) {
		t.Fatalf("put of a missing row = %d %s", status, body)
	}
	if status, body = call(alice, "PUT", base+"/"+id, `{"accountLabel":"연금","stockCode":"TESTA","quantity":2,"avgPrice":"12.5"}`); status != 200 ||
		!strings.Contains(body, `"accountLabel":"연금","stockCode":"TESTA","stockName":"Fake TESTA","market":"NASDAQ","currency":"USD","quantity":2,"avgPrice":12.5`) {
		t.Fatalf("put = %d %s", status, body)
	}
	if status, body = call(alice, "DELETE", base+"/"+id, ""); status != 200 || !strings.Contains(body, `"success":true`) {
		t.Fatalf("delete = %d %s", status, body)
	}
	if status, _ = call(alice, "DELETE", base+"/"+id, ""); status != 404 {
		t.Fatalf("second delete = %d", status)
	}
	if status, body = call(alice, "GET", base, ""); status != 200 || !strings.Contains(body, `"data":[]`) {
		t.Fatalf("list after delete = %d %s", status, body)
	}
}
