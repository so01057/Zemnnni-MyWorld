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
	MaxRows      = 200
	maxLabel     = 20
	maxMemo      = 100
	maxStockCode = 20
	maxQuantity  = 1_000_000_000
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
}

// Item is one holding as the API shows it. Currency is the one AvgPrice is in.
type Item struct {
	ID           string     `json:"id"`
	AccountLabel string     `json:"accountLabel"`
	StockCode    string     `json:"stockCode"`
	StockName    *string    `json:"stockName"`
	Market       *string    `json:"market"`
	Currency     string     `json:"currency"`
	Quantity     int64      `json:"quantity"`
	AvgPrice     jv.Decimal `json:"avgPrice"`
	Memo         *string    `json:"memo"`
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

func toItem(r Row) Item {
	return Item{ID: r.ID, AccountLabel: r.AccountLabel, StockCode: r.StockCode, StockName: r.StockName, Market: r.Market,
		Currency: currencyOf(r.StockCode, r.Country), Quantity: r.Quantity, AvgPrice: r.AvgPrice, Memo: r.Memo}
}

// Store is inv_manual_holding (Repository).
type Store interface {
	Active(ctx context.Context, userID string) ([]Row, error)
	Find(ctx context.Context, id string) (*Row, error)
	Insert(ctx context.Context, x Row, limit int) (bool, error)
	Update(ctx context.Context, x Row) error
	Retire(ctx context.Context, id, modifier string, now time.Time) error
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

func invalid(fields map[string]string) error {
	return &response.Error{Status: http.StatusBadRequest, Code: "COMMON400", Detail: "요청 값이 올바르지 않습니다.", Fields: fields}
}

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
	if in.StockCode != nil {
		r.StockCode = jv.Trim(*in.StockCode)
	}
	if n := utf8.RuneCountInString(r.StockCode); n < 1 || n > maxStockCode {
		fields["stockCode"] = "종목을 골라 주세요."
	}
	if q, ok := wholeNumber(in.Quantity); ok {
		r.Quantity = q
	} else {
		fields["quantity"] = "수량은 1 이상 10억 이하의 정수로 적어 주세요."
	}
	if p, ok := price(in.AvgPrice); ok {
		r.AvgPrice = p
	} else {
		fields["avgPrice"] = "평균단가는 0보다 크고 소수 8자리까지 적을 수 있습니다."
	}
	if in.Memo != nil {
		if memo := jv.Trim(*in.Memo); memo != "" {
			r.Memo = &memo
			if utf8.RuneCountInString(memo) > maxMemo {
				fields["memo"] = "메모는 100자까지 적을 수 있습니다."
			}
		}
	}
	return r, fields
}

// sane keeps numbers with an absurd exponent ("1e999999999") away from arithmetic.
func sane(d *jv.Decimal) bool {
	return d != nil && d.Scale() >= -maxPriceDigits && d.Scale() <= 2*maxPriceDigits
}

// wholeNumber accepts 1..maxQuantity with no fraction ("3", "3.0", not "3.5").
func wholeNumber(d *jv.Decimal) (int64, bool) {
	if !sane(d) || d.Cmp(d.SetScale(0)) != 0 {
		return 0, false
	}
	if d.Sign() <= 0 || d.Cmp(jv.FromInt(maxQuantity)) > 0 {
		return 0, false
	}
	return d.Int64(), true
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

// checked validates the input and makes sure the stock is one the master lists.
func (s *Service) checked(ctx context.Context, in Input) (Row, error) {
	r, fields := validate(in)
	if len(fields) > 0 {
		return r, invalid(fields)
	}
	m, err := s.masters.Find(ctx, r.StockCode)
	if err != nil {
		return r, err
	}
	if m == nil || m.UseYn != ids.Yes {
		return r, invalid(map[string]string{"stockCode": "종목 목록에 없는 종목입니다."})
	}
	r.StockName, r.Market, r.Country = name(m), m.Market, m.Country
	return r, nil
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

// owned is the row in use with this id: 404 when there is none, 403 when it is someone else's.
func (s *Service) owned(ctx context.Context, userID, id string) (*Row, error) {
	r, err := s.store.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if r == nil || r.UseYn != ids.Yes {
		return nil, httpx.ErrManualHoldingNotFound
	}
	if r.UserID != userID {
		slog.WarnContext(ctx, "[ManualHoldingService] 남의 직접 입력 종목 접근 거부", "userId", userID, "id", id)
		return nil, httpx.ErrManualHoldingForbidden
	}
	return r, nil
}

// Update replaces label, stock, quantity, average price and memo of the user's own row.
func (s *Service) Update(ctx context.Context, userID, id string, in Input) (Item, error) {
	old, err := s.owned(ctx, userID, id)
	if err != nil {
		return Item{}, err
	}
	r, err := s.checked(ctx, in)
	if err != nil {
		return Item{}, err
	}
	now := httpx.Now()
	r.ID, r.UserID, r.UseYn, r.CreateDt, r.Creator = old.ID, old.UserID, old.UseYn, old.CreateDt, old.Creator
	r.ModifyDt, r.Modifier = &now, &userID
	if err := s.store.Update(ctx, r); err != nil {
		if errors.Is(err, errDuplicate) {
			return Item{}, httpx.ErrManualHoldingDuplicate
		}
		return Item{}, err
	}
	slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 수정", "userId", userID, "id", id)
	return toItem(r), nil
}

// Delete takes the user's own row out of use (use_yn N).
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	if _, err := s.owned(ctx, userID, id); err != nil {
		return err
	}
	if err := s.store.Retire(ctx, id, userID, httpx.Now()); err != nil {
		return err
	}
	slog.InfoContext(ctx, "[ManualHoldingService] 직접 입력 종목 삭제", "userId", userID, "id", id)
	return nil
}

// Positions is dashboard.Manual: the user's holdings with the current price of each stock.
// A stock whose quote did not come keeps a nil price. No rows means no quote is asked.
func (s *Service) Positions(ctx context.Context, userID string) ([]dashboard.ManualPosition, error) {
	rows, err := s.store.Active(ctx, userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	codes := make([]string, 0, len(rows))
	for _, r := range rows {
		codes = append(codes, r.StockCode)
	}
	prices := s.prices.Get(ctx, codes)
	out := make([]dashboard.ManualPosition, 0, len(rows))
	for _, r := range rows {
		p := prices[r.StockCode]
		currency := currencyOf(r.StockCode, r.Country)
		if currency != broker.KRW && p.Currency != "" {
			currency = p.Currency
		}
		out = append(out, dashboard.ManualPosition{AccountLabel: r.AccountLabel, StockCode: r.StockCode, StockName: r.StockName,
			Market: r.Market, Currency: currency, Quantity: r.Quantity, AvgPrice: r.AvgPrice, CurrentPrice: p.Current})
	}
	return out, nil
}
