package broker

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// KiwoomClient is KiwoomInvestClient. Every TR is POST /api/dostk/acnt with an api-id header;
// numbers come as zero-padded signed strings and stock codes carry a one-letter prefix.
type KiwoomClient struct {
	base   string
	tokens tokenCache
}

func NewKiwoomClient(baseURL string) *KiwoomClient { return &KiwoomClient{base: baseURL} }

func (c *KiwoomClient) Code() string { return Kiwoom }

// Forget drops the token cached for this pair of app key and secret.
func (c *KiwoomClient) Forget(appKey, appSecret string) { c.tokens.forget(pairOf(appKey, appSecret)) }

var kiwoomJSON = []string{"Content-Type", "application/json;charset=UTF-8"}

// token answers {token, expires_dt "yyyyMMddHHmmss" in KST}. It is reused until 60 seconds
// before it expires; an unreadable expiry counts as 30 minutes from now.
func (c *KiwoomClient) token(ctx context.Context, appKey, appSecret string) (string, error) {
	t, err := c.tokens.obtain(ctx, pairOf(appKey, appSecret),
		func(ctx context.Context) (string, time.Time, error) { return c.issue(ctx, appKey, appSecret) })
	return t, waited(Kiwoom, err)
}

func (c *KiwoomClient) issue(ctx context.Context, appKey, appSecret string) (string, time.Time, error) {
	resp, err := callMap(ctx, post, c.base+"/oauth2/token",
		jsonBody(map[string]string{"grant_type": "client_credentials", "appkey": appKey, "secretkey": appSecret}), kiwoomJSON...)
	if err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	if err := kiwoomResult(stepIssue, resp); err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	token := jv.Text(resp["token"])
	if jv.IsBlank(token) {
		return "", time.Time{}, c.fail(ctx, stepIssue, apiError(Kiwoom, stepIssue, FailAuth, "token 없음"))
	}
	expiresDt := jv.Text(resp["expires_dt"])
	expiresAt, err := time.ParseInLocation("20060102150405", expiresDt, seoul)
	if err != nil {
		expiresAt = time.Now().Add(30 * time.Minute)
	}
	slog.InfoContext(ctx, "[KiwoomInvestClient] 토큰 발급 완료", "expires", expiresDt)
	return token, expiresAt.Add(-60 * time.Second), nil
}

// kiwoomResult reads Kiwoom's return_code: anything but 0 failed even on HTTP 200. On the token
// step, and when the message is about the token, it is an auth failure.
func kiwoomResult(step string, resp map[string]any) error {
	code := jv.Text(resp["return_code"])
	if code == "" || code == "0" {
		return nil
	}
	kind := FailResponse
	msg := jv.Text(resp["return_msg"])
	if step == stepIssue || strings.Contains(strings.ToLower(msg), "token") || strings.Contains(msg, "토큰") ||
		strings.Contains(msg, "인증") {
		kind = FailAuth
	}
	return apiError(Kiwoom, step, kind, "return_code="+code)
}

func (c *KiwoomClient) fail(ctx context.Context, step string, err error) *APIError {
	e := classify(Kiwoom, step, err)
	slog.ErrorContext(ctx, "[KiwoomInvestClient] 증권사 호출 실패", append([]any{"step", step}, failAttrs(e, err)...)...)
	return e
}

func (c *KiwoomClient) acnt(ctx context.Context, token, apiID, step string, body map[string]string) (map[string]any, error) {
	resp, err := callMap(ctx, post, c.base+"/api/dostk/acnt", jsonBody(body),
		headers(kiwoomJSON, []string{"api-id", apiID, "authorization", "Bearer " + token})...)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, errShape
	}
	if err := kiwoomResult(step, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// FetchBalance fails on a token or kt00018 failure; an answer with no rows is a real empty account.
func (c *KiwoomClient) FetchBalance(ctx context.Context, appKey, appSecret string, _ *string) (Balance, error) {
	return withToken(ctx, &c.tokens, pairOf(appKey, appSecret), "[KiwoomInvestClient]",
		func() (string, error) { return c.token(ctx, appKey, appSecret) },
		func(token string) (Balance, error) {
			resp, err := c.acnt(ctx, token, "kt00018", stepBalance, map[string]string{"qry_tp": "1", "dmst_stex_tp": "KRX"})
			var b Balance
			if err == nil {
				b, err = ParseKiwoomBalance(resp)
			}
			if err != nil {
				return Balance{}, c.fail(ctx, stepBalance, err)
			}
			return b, nil
		})
}

// FetchTransactions stays lenient: a failure logs and gives no trades.
func (c *KiwoomClient) FetchTransactions(ctx context.Context, appKey, appSecret string, _ *string) ([]Transaction, error) {
	txs, err := withToken(ctx, &c.tokens, pairOf(appKey, appSecret), "[KiwoomInvestClient]",
		func() (string, error) { return c.token(ctx, appKey, appSecret) },
		func(token string) ([]Transaction, error) {
			resp, err := c.acnt(ctx, token, "kt00007", "체결내역 조회", map[string]string{
				"ord_dt": today().Format("20060102"), "qry_tp": "4", "stk_bond_tp": "1", "sell_tp": "0",
				"stk_cd": "", "fr_ord_no": "", "dmst_stex_tp": "KRX",
			})
			var txs []Transaction
			if err == nil {
				txs, err = ParseKiwoomTransactions(resp)
			}
			if err != nil {
				return nil, c.fail(ctx, "체결내역 조회", err)
			}
			return txs, nil
		})
	if err != nil {
		return []Transaction{}, nil
	}
	return txs, nil
}

func (c *KiwoomClient) PlaceOrder(ctx context.Context, appKey, appSecret string, _, stockCode, orderType, _ *string,
	quantity int64, price *jv.Decimal) (OrderResult, error) {
	if _, err := c.token(ctx, appKey, appSecret); err != nil {
		return failedOrder(UserMessage(err)), nil
	}
	slog.InfoContext(ctx, "[KiwoomInvestClient] 주문 API 호출 (모의)", "stockCode", strOr(stockCode), "orderType", strOr(orderType),
		"quantity", quantity, "price", decText(price))
	return mockOrder(Kiwoom), nil
}

// kiwoomCode drops the one-letter prefix (A stock, J ELW, Q ETN).
func kiwoomCode(v any) string {
	raw := jv.Text(v)
	if jv.UTF16Len(raw) > 1 {
		return sub16(raw, 1, jv.UTF16Len(raw))
	}
	return raw
}

// ParseKiwoomBalance reads kt00018. Kiwoom is domestic only, so the totals are the KRW sums.
func ParseKiwoomBalance(raw map[string]any) (Balance, error) {
	if raw == nil {
		return emptyBalance(), nil
	}
	totalPurchase := jv.ToDecimal(raw["tot_pur_amt"])
	totalEval := jv.ToDecimal(raw["tot_evlt_amt"])
	totalProfit := jv.ToDecimal(raw["tot_evlt_pl"])
	profitRate := jv.ToDecimal(raw["tot_prft_rt"])
	items, err := array(raw["acnt_evlt_remn_indv_tot"])
	if err != nil {
		return Balance{}, err
	}
	positions := []Position{}
	for _, x := range items {
		item, err := entry(x)
		if err != nil {
			return Balance{}, err
		}
		positions = append(positions, Position{
			StockCode:           kiwoomCode(item["stk_cd"]),
			StockName:           str(jv.Text(item["stk_nm"])),
			Market:              str("KRX"),
			Currency:            str(KRW),
			Quantity:            jv.FromInt(jv.ToDecimal(item["rmnd_qty"]).Int64()),
			AvgPrice:            dec(jv.ToDecimal(item["pur_pric"])),
			CurrentPrice:        dec(jv.ToDecimal(item["cur_prc"])),
			EvaluationAmount:    dec(jv.ToDecimal(item["evlt_amt"])),
			EvaluationAmountKrw: dec(jv.ToDecimal(item["evlt_amt"])),
			ProfitAmount:        dec(jv.ToDecimal(item["evltv_prft"])),
			ProfitRate:          dec(jv.ToDecimal(item["prft_rt"])),
		})
	}
	slog.Info("[KiwoomInvestClient] 잔고 파싱 완료", "totalEval", totalEval.String(), "profitRate", profitRate.String(),
		"positions", len(positions))
	return Balance{
		TotalEvaluationAmount: dec(totalEval), TotalPurchaseAmount: dec(totalPurchase), TotalProfitAmount: dec(totalProfit),
		TotalProfitRate: dec(profitRate), DomesticEvaluationKrw: dec(totalEval), DomesticPurchaseKrw: dec(totalPurchase),
		ForeignEvaluationUsd: jv.Zero().Ptr(), ForeignEvaluationKrw: jv.Zero().Ptr(), ForeignPurchaseKrw: jv.Zero().Ptr(),
		UsdKrwRate: jv.Zero().Ptr(), Positions: positions,
	}, nil
}

// ParseKiwoomTransactions reads kt00007. Trades are dated today (the query is for today) and
// the amount is price × quantity.
func ParseKiwoomTransactions(raw map[string]any) ([]Transaction, error) {
	if raw == nil {
		return []Transaction{}, nil
	}
	items, err := array(raw["acnt_ord_cntr_prps_dtl"])
	if err != nil || items == nil {
		return []Transaction{}, err
	}
	out := []Transaction{}
	for _, x := range items {
		item, err := entry(x)
		if err != nil {
			return nil, err
		}
		tradeType := "SELL"
		if strings.Contains(jv.Text(item["trde_tp"]), "매수") {
			tradeType = "BUY"
		}
		qty := jv.ToDecimal(item["cntr_qty"]).Int64()
		price := jv.ToDecimal(item["cntr_uv"])
		out = append(out, Transaction{
			TradeDate: today().Format(time.DateOnly),
			StockCode: kiwoomCode(item["stk_cd"]),
			StockName: str(jv.Text(item["stk_nm"])),
			TradeType: tradeType,
			Currency:  str(KRW),
			Quantity:  qty,
			Price:     dec(price),
			Amount:    dec(price.Mul(jv.FromInt(qty))),
			Fee:       jv.Zero().Ptr(),
		})
	}
	return out, nil
}
