package holding

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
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
	mu    sync.Mutex
	rows  []Row
	locks map[string]*sync.Mutex
	pause time.Duration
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

func (m *memStore) Find(_ context.Context, userID, id string) (*Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.ID == id && r.UserID == userID && r.UseYn == "Y" {
			return &r, nil
		}
	}
	return nil, nil
}

// Insert counts and then writes with a pause between, as two statements would: only the
// user's lock keeps requests at once from passing the limit together.
func (m *memStore) Insert(_ context.Context, x Row, limit int) (bool, error) {
	lock := m.userLock(x.UserID)
	lock.Lock()
	defer lock.Unlock()
	m.mu.Lock()
	if m.clash(x) {
		m.mu.Unlock()
		return false, errDuplicate
	}
	inUse := 0
	for _, r := range m.rows {
		if r.UserID == x.UserID && r.UseYn == "Y" {
			inUse++
		}
	}
	m.mu.Unlock()
	if inUse >= limit {
		return false, nil
	}
	time.Sleep(m.pause)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, x)
	return true, nil
}

func (m *memStore) userLock(userID string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks == nil {
		m.locks = map[string]*sync.Mutex{}
	}
	if m.locks[userID] == nil {
		m.locks[userID] = &sync.Mutex{}
	}
	return m.locks[userID]
}

func (m *memStore) Update(_ context.Context, x Row) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.clash(x) {
		return false, errDuplicate
	}
	for i, r := range m.rows {
		if r.ID == x.ID && r.UserID == x.UserID && r.UseYn == "Y" {
			x.CreateDt, x.Creator = r.CreateDt, r.Creator
			m.rows[i] = x
			return true, nil
		}
	}
	return false, nil
}

// Patch writes the fields sent in one step, as the statement of the repository does.
func (m *memStore) Patch(_ context.Context, c Change) (*Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.rows {
		if r.ID != c.ID || r.UserID != c.UserID || r.UseYn != "Y" || r.StockCode != c.ExpectedStockCode {
			continue
		}
		if c.Sent.AccountLabel {
			r.AccountLabel = c.AccountLabel
		}
		if c.Sent.StockCode {
			r.StockCode = c.StockCode
		}
		if c.Sent.Quantity {
			r.Quantity = c.Quantity
		}
		if c.Sent.AvgPrice {
			r.AvgPrice = c.AvgPrice
		}
		if c.Sent.Memo {
			r.Memo = c.Memo
		}
		if c.Sent.DividendPerShare && !(c.DividendOnlyIfEmpty && r.DividendPerShare != nil) {
			r.DividendPerShare = c.DividendPerShare
		}
		if m.clash(r) {
			return nil, errDuplicate
		}
		r.ModifyDt, r.Modifier = c.ModifyDt, c.Modifier
		m.rows[i] = r
		return &r, nil
	}
	return nil, nil
}

// Retire keeps the keep most recently deleted rows of the user, as the repository does.
func (m *memStore) Retire(_ context.Context, userID, id string, now time.Time, keep int) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for i, r := range m.rows {
		if r.ID == id && r.UserID == userID && r.UseYn == "Y" {
			m.rows[i].UseYn, m.rows[i].Modifier, m.rows[i].ModifyDt = "N", &userID, &now
			found = true
		}
	}
	if !found {
		return false, nil
	}
	/* newest first; rows deleted in the same clock tick keep the order they were written in */
	var retired []Row
	for i := len(m.rows) - 1; i >= 0; i-- {
		if r := m.rows[i]; r.UserID == userID && r.UseYn == "N" {
			retired = append(retired, r)
		}
	}
	sort.SliceStable(retired, func(i, j int) bool { return retired[i].ModifyDt.After(*retired[j].ModifyDt) })
	drop := map[string]bool{}
	for i, r := range retired {
		if i >= keep {
			drop[r.ID] = true
		}
	}
	kept := m.rows[:0]
	for _, r := range m.rows {
		if !drop[r.ID] {
			kept = append(kept, r)
		}
	}
	m.rows = kept
	return true, nil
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
	// slow holds single stocks longer than hold.
	slow map[string]time.Duration
	err  error
}

// set changes the price of a stock; "" takes it away.
func (q *quotes) set(code, price string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if price == "" {
		delete(q.prices, code)
		return
	}
	q.prices[code] = price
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
	hold := q.hold
	if d, ok := q.slow[code]; ok {
		hold = d
	}
	if hold > 0 {
		select {
		case <-time.After(hold):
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

func TestCurrencyOfAStockTheMasterLost(t *testing.T) {
	for code, want := range map[string]string{"005930": "KRW", "0101N0": "KRW", "AAPL": "USD", "BRK.B": "USD"} {
		if got := currencyOf(code, nil); got != want {
			t.Errorf("currencyOf(%q) = %s", code, got)
		}
	}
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
		a.Currency != "KRW" || a.Quantity.String() != "10" || a.AvgPrice.String() != "70000.5" || *a.Memo != "연금 계좌" {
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
		`"currency":"KRW","quantity":10,"quantityText":"10","avgPrice":70000.5,"avgPriceText":"70000.5","memo":"연금 계좌",`+
		`"dividendPerShare":null,"dividendPerShareText":null}` {
		t.Fatalf("json = %s", raw)
	}
	if empty, err := svc.List(ctx, "01TESTUSERNOBODY0000000000"); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("err=%v list of nobody = %v", err, empty)
	}

	changed, err := svc.Update(ctx, alice, a.ID, in("미래", "000002", "25", "1e3"))
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID != a.ID || changed.AccountLabel != "미래" || changed.StockCode != "000002" || changed.Quantity.String() != "25" ||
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

func TestSomeoneElsesRowIsTheSame404AsAMissingOne(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	mine, err := svc.Create(ctx, alice, in("키움", "000001", "10", "1000"))
	if err != nil {
		t.Fatal(err)
	}
	missing := "01TESTROWMISSING0000000000"

	for name, id := range map[string]string{"another user's row": mine.ID, "a missing row": missing} {
		if _, err := svc.Update(ctx, bob, id, in("키움", "000001", "99", "1")); err != httpx.ErrManualHoldingNotFound {
			t.Fatalf("update of %s = %v", name, err)
		}
		if err := svc.Delete(ctx, bob, id); err != httpx.ErrManualHoldingNotFound {
			t.Fatalf("delete of %s = %v", name, err)
		}
	}
	if e := problem(t, httpx.ErrManualHoldingNotFound); e.Status != 404 || e.Code != "INV011" {
		t.Fatalf("problem = %+v", e)
	}
	if r := store.rows[0]; r.Quantity.String() != "10" || r.UseYn != "Y" || r.UserID != alice || r.ModifyDt != nil {
		t.Fatalf("row changed: %+v", r)
	}
	if list, _ := svc.List(ctx, bob); len(list) != 0 {
		t.Fatalf("bob sees %+v", list)
	}

	/* the store itself refuses a row of another user, whatever the service checked before */
	other := store.rows[0]
	other.UserID, other.Quantity = bob, jv.FromInt(99)
	if ok, err := store.Update(ctx, other); ok || err != nil || store.rows[0].Quantity.String() != "10" {
		t.Fatalf("store update of another user's row: %v %v %+v", ok, err, store.rows[0])
	}
	if ok, err := store.Retire(ctx, bob, mine.ID, time.Now(), MaxRetired); ok || err != nil || store.rows[0].UseYn != "Y" {
		t.Fatalf("store retire of another user's row: %v %v", ok, err)
	}

	/* a deleted row is gone for its owner and for everyone else alike */
	if err := svc.Delete(ctx, alice, mine.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, alice, mine.ID); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("second delete = %v", err)
	}
	if _, err := svc.Update(ctx, alice, mine.ID, in("키움", "000001", "1", "1")); err != httpx.ErrManualHoldingNotFound {
		t.Fatalf("update of a deleted row = %v", err)
	}
}

func TestControlCharactersAreRefused(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	bad := func(label, code string, memo *string) map[string]string {
		t.Helper()
		x := in(label, code, "1", "1")
		x.Memo = memo
		_, err := svc.Create(ctx, alice, x)
		e := problem(t, err)
		if e.Status != 400 || e.Code != "COMMON400" {
			t.Fatalf("problem = %+v", e)
		}
		return e.Fields
	}
	if f := bad("키\x00움", "000001", nil); f["accountLabel"] == "" || len(f) != 1 {
		t.Fatalf("NUL in a label: %v", f)
	}
	/* trimming must not hide a control character at either end */
	for _, label := range []string{"\x00키움", "키움\n", "키\t움", "키움\x7f", "키\u0085움", "\x1b[31m"} {
		if f := bad(label, "000001", nil); f["accountLabel"] == "" {
			t.Fatalf("label %q: %v", label, f)
		}
	}
	if f := bad("키움", "0000\x0001", nil); f["stockCode"] == "" {
		t.Fatalf("NUL in a stock code: %v", f)
	}
	for _, memo := range []string{"메모\x00", "\x08메모", "메\x1b모"} {
		if f := bad("키움", "000001", &memo); f["memo"] == "" || len(f) != 1 {
			t.Fatalf("memo %q: %v", memo, f)
		}
	}
	if len(store.rows) != 0 {
		t.Fatalf("a refused row was stored: %+v", store.rows)
	}

	lines := "첫 줄\n둘째 줄\r\n셋째 줄"
	x := in("키움", "000001", "1", "1")
	x.Memo = &lines
	made, err := svc.Create(ctx, alice, x)
	if err != nil || *made.Memo != lines {
		t.Fatalf("a memo keeps its line breaks: %+v, %v", made, err)
	}

	for _, id := range []string{"01TESTROW\x00", "\n", made.ID + "\x00"} {
		_, err := svc.Update(ctx, alice, id, in("키움", "000001", "2", "2"))
		if e := problem(t, err); e.Status != 400 || e.Fields["id"] == "" {
			t.Fatalf("update with id %q = %+v", id, e)
		}
		if e := problem(t, svc.Delete(ctx, alice, id)); e.Status != 400 || e.Fields["id"] == "" {
			t.Fatalf("delete with id %q = %+v", id, e)
		}
	}
	if r := store.rows[0]; r.Quantity.String() != "1" || r.UseYn != "Y" {
		t.Fatalf("row changed: %+v", r)
	}
}

func TestRowsWrittenAtOnceStayWithinTheLimit(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	store.pause = 2 * time.Millisecond
	for i := range MaxRows - 3 {
		if _, err := svc.Create(ctx, alice, in("묶음", fmt.Sprintf("BULK%03d", i), "1", "1")); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var wrote, refused atomic.Int32
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch _, err := svc.Create(ctx, alice, in("동시", fmt.Sprintf("BULK%03d", 500+i), "1", "1")); err {
			case nil:
				wrote.Add(1)
			case httpx.ErrManualHoldingLimit:
				refused.Add(1)
			default:
				t.Errorf("create: %v", err)
			}
		}()
	}
	wg.Wait()
	if wrote.Load() != 3 || refused.Load() != 17 {
		t.Fatalf("wrote %d, refused %d, want 3 and 17", wrote.Load(), refused.Load())
	}
	if list, _ := svc.List(ctx, alice); len(list) != MaxRows {
		t.Fatalf("%d rows in use, limit %d", len(list), MaxRows)
	}
}

func TestDeletedRowsAreKeptUpToFiveTimesTheLimit(t *testing.T) {
	ctx := context.Background()
	svc, store := newService(&quotes{})
	if MaxRetired != 5*MaxRows {
		t.Fatalf("MaxRetired = %d", MaxRetired)
	}
	keep, err := svc.Create(ctx, bob, in("묶음", "TESTA", "1", "1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, bob, keep.ID); err != nil {
		t.Fatal(err)
	}
	var first string
	for i := range MaxRetired + 5 {
		made, err := svc.Create(ctx, alice, in("묶음", "TESTA", "1", "1"))
		if err != nil {
			t.Fatalf("row %d: %v", i, err)
		}
		if i == 0 {
			first = made.ID
		}
		if err := svc.Delete(ctx, alice, made.ID); err != nil {
			t.Fatalf("delete %d: %v", i, err)
		}
	}
	mine, others := 0, 0
	for _, r := range store.rows {
		switch {
		case r.ID == first:
			t.Fatal("the oldest deleted row is still there")
		case r.UserID == alice:
			mine++
		default:
			others++
		}
	}
	if mine != MaxRetired || others != 1 {
		t.Fatalf("alice keeps %d deleted rows, others %d; want %d and 1", mine, others, MaxRetired)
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
		"blank label":              {in("   ", "000001", "1", "1"), "accountLabel"},
		"label of 21":              {in(long, "000001", "1", "1"), "accountLabel"},
		"blank stock":              {in("키움", " ", "1", "1"), "stockCode"},
		"unknown stock":            {in("키움", "999999", "1", "1"), "stockCode"},
		"stock out of use":         {in("키움", "000009", "1", "1"), "stockCode"},
		"zero quantity":            {in("키움", "000001", "0", "1"), "quantity"},
		"negative quantity":        {in("키움", "000001", "-3", "1"), "quantity"},
		"nine decimals of a share": {in("키움", "000001", "0.123456789", "1"), "quantity"},
		"just over the most":       {in("키움", "000001", "1000000000.5", "1"), "quantity"},
		"huge quantity":            {in("키움", "000001", "1000000001", "1"), "quantity"},
		"absurd quantity":          {in("키움", "000001", "1e999999999", "1"), "quantity"},
		"zero price":               {in("키움", "000001", "1", "0"), "avgPrice"},
		"negative price":           {in("키움", "000001", "1", "-0.01"), "avgPrice"},
		"nine decimals":            {in("키움", "000001", "1", "1.123456789"), "avgPrice"},
		"a trillion":               {in("키움", "000001", "1", "1000000000000"), "avgPrice"},
		"absurd price":             {in("키움", "000001", "1", "1e-999999999"), "avgPrice"},
		"memo of 101":              {Input{AccountLabel: ptr("키움"), StockCode: ptr("000001"), Quantity: in("", "", "1", "1").Quantity, AvgPrice: in("", "", "1", "1").AvgPrice, Memo: &memo}, "memo"},
		"both numbers wrong":       {in("키움", "000001", "0", "0"), "quantity"},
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
	if got, err := svc.Create(ctx, alice, in("키움", "000001", "3.0", "0.00000001")); err != nil || got.Quantity.String() != "3" ||
		got.AvgPrice.PlainString() != "0.00000001" {
		t.Fatalf("err=%v got = %+v", err, got)
	}
	/* a fraction of a share is kept as it was written, without the zeros at its end */
	for written, want := range map[string]string{"0.25": "0.25", "1.50": "1.5", "0.00000001": "0.00000001", "2.5e-1": "0.25"} {
		got, err := svc.Create(ctx, alice, in("소수 "+written, "000002", written, "1"))
		if err != nil || got.Quantity.PlainString() != want {
			t.Fatalf("quantity %s: err=%v got = %+v", written, err, got)
		}
		if raw, _ := json.Marshal(got); !strings.Contains(string(raw), `"quantity":`+want+`,`) && want != "0.00000001" {
			t.Fatalf("quantity %s in JSON = %s", written, raw)
		}
	}

	/* an update is checked the same way and leaves the row alone */
	mine, _ := svc.List(ctx, alice)
	_, err := svc.Update(ctx, alice, mine[0].ID, in("키움", "999999", "0", "1"))
	if e := problem(t, err); e.Fields["quantity"] == "" || store.rows[0].Quantity.String() != "1000000000" {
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
		first.Currency != "KRW" || first.Quantity.String() != "10" || first.AvgPrice.String() != "1000" || first.CurrentPrice.String() != "1500" {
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
	var clock sync.Mutex
	p.now = func() time.Time {
		clock.Lock()
		defer clock.Unlock()
		return now
	}
	pass := func(d time.Duration) {
		clock.Lock()
		defer clock.Unlock()
		now = now.Add(d)
	}

	codes := []string{"000001", "000002", "000001"}
	got := p.Get(ctx, alice, won(codes))
	if got["000001"].Current.String() != "1500" || got["000001"].Currency != "KRW" || got["000002"].Current != nil {
		t.Fatalf("got = %+v", got)
	}
	pass(9 * time.Second)
	/* the cache is shared: another user asks nothing either */
	p.Get(ctx, bob, won(codes))
	if q.count("000001") != 1 || q.count("000002") != 1 {
		t.Fatalf("within 10s, a missing price included: calls = %v", q.calls)
	}
	pass(time.Second)
	q.set("000001", "1600")
	if got = p.Get(ctx, alice, won(codes)); got["000001"].Current.String() != "1600" || q.count("000001") != 2 || q.count("000002") != 2 {
		t.Fatalf("after 10s: got = %+v calls = %v", got, q.calls)
	}

	/* a quote that fails or is not above zero is a missing price, not an error */
	failing := NewPrices(&quotes{err: errors.New("lookup failed")})
	if got := failing.Get(ctx, alice, won([]string{"000001"})); got["000001"].Current != nil {
		t.Fatalf("failing = %+v", got)
	}
	zero := NewPrices(&quotes{prices: map[string]string{"000001": "0"}})
	if got := zero.Get(ctx, alice, won([]string{"000001"})); got["000001"].Current != nil {
		t.Fatalf("zero = %+v", got)
	}

	/* a caller who went away does not stop the call: the next one finds the price */
	gone, cancel := context.WithCancel(ctx)
	cancel()
	q2 := &quotes{prices: map[string]string{"000001": "1500"}, hold: 20 * time.Millisecond}
	p2 := NewPrices(q2)
	p2.Get(gone, alice, won([]string{"000001"}))
	if got := p2.Get(ctx, bob, won([]string{"000001"})); got["000001"].Current == nil || q2.count("000001") != 1 {
		t.Fatalf("after a cancelled call = %+v, calls %v", got, q2.calls)
	}
}

func TestLastPriceStandsInWhenANewOneDoesNotCome(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"000001": "1500"}}
	p := NewPrices(q)
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var clock sync.Mutex
	p.now = func() time.Time {
		clock.Lock()
		defer clock.Unlock()
		return now
	}
	pass := func(d time.Duration) {
		clock.Lock()
		defer clock.Unlock()
		now = now.Add(d)
	}
	if got := p.Get(ctx, alice, won([]string{"000001"})); got["000001"].Current.String() != "1500" {
		t.Fatalf("got = %+v", got)
	}
	q.set("000001", "")
	pass(priceTTL)
	if got := p.Get(ctx, alice, won([]string{"000001"})); got["000001"].Current == nil || got["000001"].Current.String() != "1500" || q.count("000001") != 2 {
		t.Fatalf("a failed refresh keeps the last price: %+v, calls %v", got, q.calls)
	}
	pass(priceKeep)
	if got := p.Get(ctx, alice, won([]string{"000001"})); got["000001"].Current != nil {
		t.Fatalf("a price older than priceKeep is not shown: %+v", got)
	}
}

func TestSlowQuotesDoNotHoldTheDashboardOrAnotherUser(t *testing.T) {
	ctx := context.Background()
	q := &quotes{prices: map[string]string{"000001": "1500", "TESTA": "20"}, slow: map[string]time.Duration{}}
	var mine []string
	for i := range 30 {
		code := fmt.Sprintf("BULK%03d", i)
		mine = append(mine, code)
		q.prices[code] = "10"
		q.slow[code] = 400 * time.Millisecond
	}
	p := NewPrices(q)
	p.wait = 150 * time.Millisecond

	/* alice holds 30 slow stocks: her dashboard comes back at the deadline with what it has */
	started := time.Now()
	aliceDone := make(chan map[string]Price, 1)
	go func() { aliceDone <- p.Get(ctx, alice, won(append([]string{"000001"}, mine...))) }()

	/* bob asks while alice's calls fill her slots: his own stock is not queued behind hers, and
	   the stock they share comes from the same cache */
	time.Sleep(30 * time.Millisecond)
	bobStarted := time.Now()
	got := p.Get(ctx, bob, won([]string{"TESTA", "000001"}))
	if took := time.Since(bobStarted); took > 100*time.Millisecond {
		t.Fatalf("bob waited %s behind alice", took)
	}
	if got["TESTA"].Current == nil || got["TESTA"].Current.String() != "20" || got["000001"].Current == nil || q.count("000001") != 1 {
		t.Fatalf("bob's prices = %+v, calls of the shared stock %d", got, q.count("000001"))
	}
	/* a stock of alice's that still waits for one of her slots is asked on bob's slot */
	queued := ""
	p.mu.Lock()
	for code, f := range p.flights {
		if !f.claimed {
			queued = code
			break
		}
	}
	p.mu.Unlock()
	if queued == "" {
		t.Fatal("none of alice's calls waits for a slot; the test did not test it")
	}
	p.Get(ctx, bob, won([]string{queued}))
	if peak := q.peak.Load(); peak <= priceWorkers || peak > 2*priceWorkers {
		t.Fatalf("%d quotes ran at once, want alice's %d and bob's own", peak, priceWorkers)
	}

	first := <-aliceDone
	if took := time.Since(started); took > 350*time.Millisecond {
		t.Fatalf("alice's dashboard took %s, the deadline is %s", took, p.wait)
	}
	if len(first) != 31 || first["000001"].Current == nil {
		t.Fatalf("alice gets what came in time: %d prices, fast one %+v", len(first), first["000001"])
	}
	missing := 0
	for _, code := range mine {
		if first[code].Current == nil {
			missing++
		}
	}
	if missing == 0 {
		t.Fatal("every slow quote came before the deadline; the test did not test it")
	}

	/* the calls went on after the deadline, so later rounds have every price */
	deadline := time.Now().Add(10 * time.Second)
	for {
		all := p.Get(ctx, alice, won(mine))
		missing = 0
		for _, code := range mine {
			if all[code].Current == nil {
				missing++
			}
		}
		if missing == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d prices never came", missing)
		}
	}
	for _, code := range mine {
		if q.count(code) != 1 {
			t.Fatalf("%s was asked %d times", code, q.count(code))
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.flights) != 0 {
		t.Fatalf("%d calls are still listed", len(p.flights))
	}
}

func TestPricesAskAFewQuotesAtATimePerUser(t *testing.T) {
	q := &quotes{prices: map[string]string{}, hold: 20 * time.Millisecond}
	var codes []string
	for i := range 30 {
		code := fmt.Sprintf("BULK%03d", i)
		codes = append(codes, code)
		q.prices[code] = "10"
	}
	p := NewPrices(q)
	if got := p.Get(context.Background(), alice, won(codes)); len(got) != 30 || got[codes[29]].Current == nil {
		t.Fatalf("got = %+v", got)
	}
	if peak := q.peak.Load(); peak > priceWorkers || peak < 2 {
		t.Fatalf("%d quotes of one user ran at once, want 2..%d", peak, priceWorkers)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.Lock()
		users := len(p.users)
		p.mu.Unlock()
		if users == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d users still hold slots", users)
		}
		time.Sleep(time.Millisecond)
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
	for _, c := range []struct{ method, path string }{{"GET", base}, {"POST", base}, {"PUT", base + "/x"}, {"PATCH", base + "/x"}, {"DELETE", base + "/x"}} {
		if status, body := call("", c.method, c.path, `{}`); status != 401 || !strings.Contains(body, `"code":"COMMON401"`) {
			t.Errorf("%s %s without a user = %d %s", c.method, c.path, status, body)
		}
	}

	status, body := call(alice, "POST", base, `{"accountLabel":"키움","stockCode":"000001","quantity":"10","avgPrice":70000.5,"memo":null}`)
	if status != 200 || !strings.Contains(body, `"success":true`) || !strings.Contains(body, `"quantity":10,"quantityText":"10","avgPrice":70000.5,"avgPriceText":"70000.5","memo":null`) {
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

	status, body = call(alice, "POST", base, `{"accountLabel":"","stockCode":"000001","quantity":0,"avgPrice":"abc"}`)
	if status != 400 || !strings.Contains(body, "요청 본문을 읽을 수 없습니다.") {
		t.Fatalf("a price that is not a number = %d %s", status, body)
	}
	status, body = call(alice, "POST", base, `{"accountLabel":"","stockCode":"000001","quantity":0,"avgPrice":-1}`)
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

	if status, body = call(bob, "PUT", base+"/"+id, `{"accountLabel":"키움","stockCode":"000001","quantity":1,"avgPrice":1}`); status != 404 ||
		!strings.Contains(body, `"code":"INV011"`) {
		t.Fatalf("put by another user = %d %s", status, body)
	}
	if status, body = call(bob, "DELETE", base+"/"+id, ""); status != 404 || !strings.Contains(body, `"code":"INV011"`) {
		t.Fatalf("delete by another user = %d %s", status, body)
	}
	/* a NUL in the path id or in a name is a 400, not a database error */
	if status, body = call(alice, "DELETE", base+"/01TESTROW%00", ""); status != 400 || !strings.Contains(body, `"id":`) {
		t.Fatalf("delete with a NUL in the id = %d %s", status, body)
	}
	if status, body = call(alice, "POST", base, `{"accountLabel":"키\u0000움","stockCode":"000002","quantity":1,"avgPrice":1}`); status != 400 ||
		!strings.Contains(body, "제어 문자") {
		t.Fatalf("post with a NUL in the label = %d %s", status, body)
	}
	if status, body = call(bob, "GET", base, ""); status != 200 || !strings.Contains(body, `"data":[]`) {
		t.Fatalf("list of another user = %d %s", status, body)
	}
	if status, body = call(alice, "PUT", base+"/01TESTROWMISSING0000000000", `{}`); status != 404 || !strings.Contains(body, `"code":"INV011"`) {
		t.Fatalf("put of a missing row = %d %s", status, body)
	}
	if status, body = call(alice, "PUT", base+"/"+id, `{"accountLabel":"연금","stockCode":"TESTA","quantity":2,"avgPrice":"12.5"}`); status != 200 ||
		!strings.Contains(body, `"accountLabel":"연금","stockCode":"TESTA","stockName":"Fake TESTA","market":"NASDAQ","currency":"USD","quantity":2,"quantityText":"2","avgPrice":12.5,"avgPriceText":"12.5"`) {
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

func TestDividendPerShareIsOptionalAndGoesToTheDashboard(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService(&quotes{prices: map[string]string{"000001": "1500"}})
	with := func(d string) Input {
		x := in("키움", "000001", "10", "1000")
		v := dec(d)
		x.DividendPerShare = &v
		return x
	}
	for _, bad := range []string{"-1", "0.123456789", "1e30"} {
		_, err := svc.Create(ctx, alice, with(bad))
		if e := problem(t, err); e.Status != 400 || len(e.Fields) != 1 || e.Fields["dividendPerShare"] == "" {
			t.Errorf("%s = %+v", bad, e)
		}
	}
	made, err := svc.Create(ctx, alice, with("361.50"))
	if err != nil || made.DividendPerShare.String() != "361.50" && made.DividendPerShare.String() != "361.5" || *made.DividendPerShareText != "361.5" {
		t.Fatalf("%+v, %v", made, err)
	}
	out, err := svc.Positions(ctx, alice)
	if err != nil || len(out) != 1 || out[0].DividendPerShare == nil {
		t.Fatalf("positions = %+v, %v", out, err)
	}
	if made, err = svc.Update(ctx, alice, made.ID, with("0")); err != nil || made.DividendPerShare == nil || !made.DividendPerShare.IsZero() {
		t.Fatalf("zero = %+v, %v", made, err)
	}
	/* a change without the field clears it, like the memo */
	if made, err = svc.Update(ctx, alice, made.ID, in("키움", "000001", "10", "1000")); err != nil || made.DividendPerShare != nil {
		t.Fatalf("left out = %+v, %v", made, err)
	}
}
