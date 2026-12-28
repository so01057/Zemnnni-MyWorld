package holding

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/so01057/Zemnnni-MyWorld/go-common/ids"
	"github.com/so01057/Zemnnni-MyWorld/go-common/response"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/broker"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/dashboard"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/stock"
)

// Limits of one holding and of one user.
const (
	MaxRows = 200
	/* deleted rows kept per user; older ones are removed when a row is deleted */
	MaxRetired   = 5 * MaxRows
	maxLabel     = 20
	maxMemo      = 100
	maxStockCode = 20
	maxQuantity  = 1_000_000_000
	/* quantity is numeric(24,8): a fraction of a share down to eight decimals */
	maxQuantityScale = 8
	/* avg_price is numeric(24,8) and stays under a trillion */
	maxPriceScale  = 8
	maxPriceDigits = 12
)

// Input is the body of POST and PUT. Nil is an absent or null field.
type Input struct {
	AccountLabel *string
	StockCode    *string
	Quantity     *jv.Decimal
	AvgPrice     *jv.Decimal
	Memo         *string
	// DividendPerShare is the yearly dividend of one share, optional.
	DividendPerShare *jv.Decimal
}

// Sent names the fields a PATCH brought, null ones too.
type Sent struct {
	AccountLabel, StockCode, Quantity, AvgPrice, Memo, DividendPerShare bool
}

// PatchInput is the body of PATCH: only the fields in Sent are written.
type PatchInput struct {
	Input
	Sent Sent
	// ExpectedStockCode is the stock the screen showed, required. A price or a dividend belongs to
	// a stock, so a row that holds another one by now is left alone.
	ExpectedStockCode *string
	// DividendOnlyIfEmpty writes the dividend only when the row has none.
	DividendOnlyIfEmpty bool
}

// Item is one holding as the API shows it. Currency is the one AvgPrice is in. Quantity is a
// JSON number that keeps a fraction of a share: 3 shares are 3, a quarter is 0.25. A browser
// reads a JSON number as a double and loses digits past about the sixteenth, so QuantityText
// and AvgPriceText carry the stored values as text, to be sent back in a PUT as they are.
type Item struct {
	ID           string     `json:"id"`
	AccountLabel string     `json:"accountLabel"`
	StockCode    string     `json:"stockCode"`
	StockName    *string    `json:"stockName"`
	Market       *string    `json:"market"`
	Currency     string     `json:"currency"`
	Quantity     jv.Decimal `json:"quantity"`
	QuantityText string     `json:"quantityText"`
	AvgPrice     jv.Decimal `json:"avgPrice"`
	AvgPriceText string     `json:"avgPriceText"`
	Memo         *string    `json:"memo"`
	// DividendPerShare is the yearly dividend of one share the user wrote, in Currency, before
	// tax; null when they wrote none. DividendPerShareText is it as text, like QuantityText.
	DividendPerShare     *jv.Decimal `json:"dividendPerShare"`
	DividendPerShareText *string     `json:"dividendPerShareText"`
}

// currencyOf is the currency a holding's average price is written in: KRW for a KR stock, USD
// for the rest. A stock the master lost falls back on the shape of its code.
func currencyOf(code string, country *string) string {
	c := stock.CountryOf(code)
	if country != nil {
		c = *country
	}
	if c == "KR" {
		return broker.KRW
	}
	return broker.USD
}

// exact is the number in full: no exponent and no zeros at the end of the fraction.
func exact(d jv.Decimal) string { return d.Trimmed().PlainString() }

func toItem(r Row) Item {
	var dividend *string
	if r.DividendPerShare != nil {
		s := exact(*r.DividendPerShare)
		dividend = &s
	}
	return Item{DividendPerShare: r.DividendPerShare, DividendPerShareText: dividend, ID: r.ID, AccountLabel: r.AccountLabel, StockCode: r.StockCode, StockName: r.StockName, Market: r.Market,
		Currency: currencyOf(r.StockCode, r.Country), Quantity: r.Quantity, QuantityText: exact(r.Quantity),
		AvgPrice: r.AvgPrice, AvgPriceText: exact(r.AvgPrice), Memo: r.Memo}
}

// Store is inv_manual_holding (Repository).
type Store interface {
	Active(ctx context.Context, userID string) ([]Row, error)
	Find(ctx context.Context, userID, id string) (*Row, error)
	Insert(ctx context.Context, x Row, limit int) (bool, error)
	Update(ctx context.Context, x Row) (bool, error)
	Patch(ctx context.Context, c Change) (*Row, error)
	Retire(ctx context.Context, userID, id string, now time.Time, keep int) (bool, error)
}

// Service is the hand-written holdings of a user: the CRUD API and, as dashboard.Manual, the
// priced positions the dashboard adds.
type Service struct {
	store   Store
	masters stock.MasterFinder
	prices  *Prices
}

func NewService(store Store, masters stock.MasterFinder, quotes Quoter) *Service {
	return &Service{store: store, masters: masters, prices: NewPrices(quotes)}
}

// WithLive asks the prices of the user's own Toss key first (market.Prices). Without it, and for a
// user without a key, every price is a shared quote.
func (s *Service) WithLive(live LivePrices) *Service {
	s.prices.live = live
	return s
}

func invalid(fields map[string]string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
}

// control reports NUL or another control character in a text field as it was sent, before any
// trimming. Only a memo may hold line breaks.
func control(v *string, newlines bool) bool { return v != nil && jv.HasControl(*v, newlines) }

// validate checks every field and reports all that are wrong at once, by field name.
func validate(in Input) (Row, map[string]string) {
	var r Row
	fields := map[string]string{}
	if in.AccountLabel != nil {
		r.AccountLabel = jv.Trim(*in.AccountLabel)
	}
	if n := utf8.RuneCountInString(r.AccountLabel); n < 1 || n > maxLabel {
		fields["accountLabel"] = "계좌 묶음 이름은 1~20자로 적어 주세요."
	}
	if control(in.AccountLabel, false) {
		fields["accountLabel"] = "계좌 묶음 이름에는 제어 문자를 쓸 수 없습니다."
	}
	if in.StockCode != nil {
		r.StockCode = jv.Trim(*in.StockCode)
	}
	if n := utf8.RuneCountInString(r.StockCode); n < 1 || n > maxStockCode || control(in.StockCode, false) {
		fields["stockCode"] = "종목을 골라 주세요."
	}
	if q, ok := quantity(in.Quantity); ok {
		r.Quantity = q
	} else {
		fields["quantity"] = "수량은 0보다 크고 10억 이하로, 소수 8자리까지 적을 수 있습니다."
	}
	if p, ok := price(in.AvgPrice); ok {
		r.AvgPrice = p
	} else {
		fields["avgPrice"] = "평균단가는 0보다 크고 소수 8자리까지 적을 수 있습니다."
	}
	if in.DividendPerShare != nil {
		if d, ok := dividend(in.DividendPerShare); ok {
			r.DividendPerShare = &d
		} else {
			fields["dividendPerShare"] = "주당 배당금은 0 이상으로, 소수 8자리까지 적을 수 있습니다."
		}
	}
	if in.Memo != nil {
		if memo := jv.Trim(*in.Memo); memo != "" {
			r.Memo = &memo
			if utf8.RuneCountInString(memo) > maxMemo {
				fields["memo"] = "메모는 100자까지 적을 수 있습니다."
			}
		}
		if control(in.Memo, true) {
			fields["memo"] = "메모에는 줄바꿈 말고 다른 제어 문자를 쓸 수 없습니다."
		}
	}
	return r, fields
}

// sane keeps numbers with an absurd exponent ("1e999999999") away from arithmetic.
func sane(d *jv.Decimal) bool {
	return d != nil && d.Scale() >= -maxPriceDigits && d.Scale() <= 2*maxPriceDigits
}

// quantity accepts a number above 0 and up to maxQuantity with at most maxQuantityScale
// decimals ("3", "0.25", not "0" or "0.123456789"), and returns it without trailing zeros
// ("3.0" is 3).
func quantity(d *jv.Decimal) (jv.Decimal, bool) {
	if !sane(d) || d.Sign() <= 0 || d.Cmp(jv.FromInt(maxQuantity)) > 0 {
		return jv.Zero(), false
	}
	q := d.Trimmed()
	if q.Scale() > maxQuantityScale {
		return jv.Zero(), false
	}
	return q, true
}

// price accepts a number above 0, under a trillion, with at most maxPriceScale decimals, and
// returns it without trailing zeros.
func price(d *jv.Decimal) (jv.Decimal, bool) {
	if !sane(d) || d.Sign() <= 0 {
		return jv.Zero(), false
	}
	plain, err := jv.Parse(trimScale(d.PlainString()))
	if err != nil || plain.Scale() > maxPriceScale {
		return jv.Zero(), false
	}
	limit := jv.FromInt(1)
	for range maxPriceDigits {
		limit = limit.Mul(jv.FromInt(10))
	}
	if plain.Cmp(limit) >= 0 {
		return jv.Zero(), false
	}
	return plain, true
}

// dividend accepts what price does, and zero: the stock pays none.
func dividend(d *jv.Decimal) (jv.Decimal, bool) {
	if sane(d) && d.IsZero() {
		return jv.Zero(), true
	}
	return price(d)
}

// checked validates the input and makes sure the stock is one the master lists.
func (s *Service) checked(ctx context.Context, in Input) (Row, error) {
	r, fields := validate(in)
	if len(fields) > 0 {
		return r, invalid(fields)
	}
	m, err := s.listed(ctx, r.StockCode)
	if err != nil {
		return r, err
	}
	r.StockName, r.Market, r.Country = name(m), m.Market, m.Country
	return r, nil
}

// listed is the stock in the master, or a 400 when it is not there or no longer in use.
func (s *Service) listed(ctx context.Context, code string) (*stock.Master, error) {
	m, err := s.masters.Find(ctx, code)
	if err != nil {
		return nil, err
	}
	if m == nil || m.UseYn != ids.Yes {
		return nil, invalid(map[string]string{"stockCode": "종목 목록에 없는 종목입니다."})
	}
	return m, nil
}

func name(m *stock.Master) *string {
	if m.NameKr != nil && *m.NameKr != "" {
		return m.NameKr
	}
	return m.NameEn
}

// List is the user's holdings in use.
func (s *Service) List(ctx context.Context, userID string) ([]Item, error) {
	rows, err := s.store.Active(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, toItem(r))
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, userID string, in Input) (Item, error) {
	r, err := s.checked(ctx, in)
	if err != nil {
		return Item{}, err
	}
	r.ID, r.UserID, r.UseYn, r.CreateDt, r.Creator = ids.NewULID(), userID, ids.Yes, httpx.Now(), &userID
	wrote, err := s.store.Insert(ctx, r, MaxRows)
	if errors.Is(err, errDuplicate) {
		return Item{}, httpx.ErrManualHoldingDuplicate
	}
	if err != nil {
		return Item{}, err
	}
	if !wrote {
		return Item{}, httpx.ErrManualHoldingLimit
	}
	slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 추가", "userId", userID, "id", r.ID)
	return toItem(r), nil
}

// own makes sure the user has a row in use with this id. A row of someone else, a deleted row
// and a row that never was are the same 404, so an id tells nothing about other users' rows.
// An id with a control character is a 400.
func (s *Service) own(ctx context.Context, userID, id string) error {
	if jv.HasControl(id, false) {
		return invalid(map[string]string{"id": "주소의 id가 올바르지 않습니다."})
	}
	r, err := s.store.Find(ctx, userID, id)
	if err != nil {
		return err
	}
	if r == nil {
		return httpx.ErrManualHoldingNotFound
	}
	return nil
}

// Update replaces label, stock, quantity, average price, memo and dividend of the user's own row.
func (s *Service) Update(ctx context.Context, userID, id string, in Input) (Item, error) {
	if err := s.own(ctx, userID, id); err != nil {
		return Item{}, err
	}
	r, err := s.checked(ctx, in)
	if err != nil {
		return Item{}, err
	}
	now := httpx.Now()
	r.ID, r.UserID, r.UseYn, r.ModifyDt, r.Modifier = id, userID, ids.Yes, &now, &userID
	updated, err := s.store.Update(ctx, r)
	if errors.Is(err, errDuplicate) {
		return Item{}, httpx.ErrManualHoldingDuplicate
	}
	if err != nil {
		return Item{}, err
	}
	if !updated {
		return Item{}, httpx.ErrManualHoldingNotFound
	}
	slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 수정", "userId", userID, "id", id)
	return toItem(r), nil
}

// change checks the fields a PATCH sent, as validate does, and says what to write. A new stock
// needs its own quantity and average price, and drops the dividend of the one before.
func change(in PatchInput) (Change, map[string]string) {
	r, wrong := validate(in.Input)
	c := Change{Row: r, Sent: in.Sent, DividendOnlyIfEmpty: in.DividendOnlyIfEmpty}
	if in.ExpectedStockCode != nil {
		c.ExpectedStockCode = jv.Trim(*in.ExpectedStockCode)
	}
	n := utf8.RuneCountInString(c.ExpectedStockCode)
	expected := n >= 1 && n <= maxStockCode && !control(in.ExpectedStockCode, false)
	moves := expected && c.Sent.StockCode && wrong["stockCode"] == "" && r.StockCode != c.ExpectedStockCode
	fields := map[string]string{}
	for name, asked := range map[string]bool{"accountLabel": c.Sent.AccountLabel, "stockCode": c.Sent.StockCode,
		"quantity": c.Sent.Quantity || moves, "avgPrice": c.Sent.AvgPrice || moves, "memo": c.Sent.Memo, "dividendPerShare": c.Sent.DividendPerShare} {
		if asked && wrong[name] != "" {
			fields[name] = wrong[name]
		}
	}
	if !expected {
		fields["expectedStockCode"] = "보고 있던 종목을 함께 보내 주세요."
	}
	if moves {
		/* the stored dividend is the other stock's: it goes, and what was sent is written */
		c.Sent.DividendPerShare, c.DividendOnlyIfEmpty = true, false
	}
	return c, fields
}

// Patch writes the fields that were sent on the user's own row and leaves the others as they are
// stored, also when another request changes them at the same time. It answers with the stored row.
func (s *Service) Patch(ctx context.Context, userID, id string, in PatchInput) (Item, error) {
	if jv.HasControl(id, false) {
		return Item{}, invalid(map[string]string{"id": "주소의 id가 올바르지 않습니다."})
	}
	c, fields := change(in)
	if len(fields) > 0 {
		return Item{}, invalid(fields)
	}
	if c.Sent.StockCode {
		if _, err := s.listed(ctx, c.StockCode); err != nil {
			return Item{}, err
		}
	}
	if c.Sent != (Sent{}) {
		now := httpx.Now()
		c.ID, c.UserID, c.ModifyDt, c.Modifier = id, userID, &now, &userID
		r, err := s.store.Patch(ctx, c)
		if errors.Is(err, errDuplicate) {
			return Item{}, httpx.ErrManualHoldingDuplicate
		}
		if err != nil {
			return Item{}, err
		}
		if r != nil {
			slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 일부 수정", "userId", userID, "id", id)
			return toItem(*r), nil
		}
	}
	/* nothing to write, or no row took it: gone, or it holds another stock */
	r, err := s.store.Find(ctx, userID, id)
	if err != nil {
		return Item{}, err
	}
	if r == nil {
		return Item{}, httpx.ErrManualHoldingNotFound
	}
	if c.Sent != (Sent{}) || r.StockCode != c.ExpectedStockCode {
		return Item{}, httpx.ErrManualHoldingMoved
	}
	return toItem(*r), nil
}

// Delete takes the user's own row out of use (use_yn N). The store keeps the MaxRetired most
// recently deleted rows of the user and removes older ones.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	if jv.HasControl(id, false) {
		return invalid(map[string]string{"id": "주소의 id가 올바르지 않습니다."})
	}
	retired, err := s.store.Retire(ctx, userID, id, httpx.Now(), MaxRetired)
	if err != nil {
		return err
	}
	if !retired {
		return httpx.ErrManualHoldingNotFound
	}
	slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 삭제", "userId", userID, "id", id)
	return nil
}

// Positions is dashboard.Manual: the user's holdings with the current price of each stock, from
// their Toss key when they have one that gives it.
// A stock whose quote did not come in time shows the last price Prices still keeps, or a nil
// price. No rows means no quote is asked.
func (s *Service) Positions(ctx context.Context, userID string) ([]dashboard.ManualPosition, error) {
	rows, err := s.store.Active(ctx, userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	want := make(map[string]string, len(rows))
	for _, r := range rows {
		want[r.StockCode] = currencyOf(r.StockCode, r.Country)
	}
	prices := s.prices.Get(ctx, userID, want)
	out := make([]dashboard.ManualPosition, 0, len(rows))
	for _, r := range rows {
		p := prices[r.StockCode]
		currency := currencyOf(r.StockCode, r.Country)
		if currency != broker.KRW && p.Currency != "" {
			currency = p.Currency
		}
		out = append(out, dashboard.ManualPosition{AccountLabel: r.AccountLabel, StockCode: r.StockCode, StockName: r.StockName,
			Market: r.Market, Currency: currency, Quantity: r.Quantity, AvgPrice: r.AvgPrice, CurrentPrice: p.Current, PriceReadAt: p.ReadAt,
			DividendPerShare: r.DividendPerShare})
	}
	return out, nil
}
