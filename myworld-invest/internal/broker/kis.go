package broker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// KISClient is KisInvestClient (domestic stocks only). It asks for a new token on every call,
// as the Java client did, and uses fixed paths rather than the config table.
type KISClient struct {
	base string
}

func NewKISClient(baseURL string) *KISClient { return &KISClient{base: baseURL} }

func (c *KISClient) Code() string { return KIS }

// errNullAccount is the NullPointerException Java hit on a key with no account number.
var errNullAccount = errors.New("[KisInvestClient] account number is null")

func (c *KISClient) token(ctx context.Context, appKey, appSecret string) string {
	resp, err := callMap(ctx, post, c.base+"/oauth2/tokenP",
		jsonBody(map[string]string{"grant_type": "client_credentials", "appkey": appKey, "appsecret": appSecret}),
		tossJSON...)
	if err != nil {
		slog.Error("[KisInvestClient] 토큰 발급 실패", "err", err)
		return ""
	}
	if resp == nil {
		return ""
	}
	t, ok := resp["access_token"].(string)
	if !ok && resp["access_token"] != nil {
		slog.Error("[KisInvestClient] 토큰 발급 실패", "err", errShape)
	}
	return t
}

func (c *KISClient) kisHeaders(token, appKey, appSecret, trID string) []string {
	return headers(tossJSON, []string{"authorization", "Bearer " + token, "appkey", appKey, "appsecret", appSecret, "tr_id", trID})
}

func (c *KISClient) FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error) {
	token := c.token(ctx, appKey, appSecret)
	if token == "" {
		return kisEmptyBalance(), nil
	}
	b, err := func() (Balance, error) {
		if accountNo == nil {
			return Balance{}, errNullAccount
		}
		cano, prdt := splitAccount(*accountNo)
		url := c.base + "/uapi/domestic-stock/v1/trading/inquire-balance?" + jv.Query(
			"CANO", cano, "ACNT_PRDT_CD", prdt, "AFHR_FLPR_YN", "N", "OFL_YN", "", "INQR_DVSN", "02", "UNPR_DVSN", "01",
			"FUND_STTL_ICLD_YN", "N", "FNCG_AMT_AUTO_RDPT_YN", "N", "PRCS_DVSN", "01", "CTX_AREA_FK100", "", "CTX_AREA_NK100", "")
		resp, err := callMap(ctx, get, url, nil, c.kisHeaders(token, appKey, appSecret, "TTTC8434R")...)
		if err != nil {
			return Balance{}, err
		}
		return ParseKISBalance(resp)
	}()
	if err != nil {
		slog.Error("[KisInvestClient] 잔고 조회 실패", "err", err)
		return kisEmptyBalance(), nil
	}
	return b, nil
}

func (c *KISClient) FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error) {
	token := c.token(ctx, appKey, appSecret)
	if token == "" {
		return []Transaction{}, nil
	}
	txs, err := func() ([]Transaction, error) {
		if accountNo == nil {
			return nil, errNullAccount
		}
		cano, prdt := splitAccount(*accountNo)
		now := today()
		url := c.base + "/uapi/domestic-stock/v1/trading/inquire-daily-ccld?" + jv.Query(
			"CANO", cano, "ACNT_PRDT_CD", prdt, "INQR_STRT_DT", now.AddDate(0, 0, -30).Format("20060102"),
			"INQR_END_DT", now.Format("20060102"), "SLL_BUY_DVSN_CD", "00", "INQR_DVSN", "00", "PDNO", "",
			"CCLD_DVSN", "01", "ORD_GNO_BRNO", "", "ODNO", "", "INQR_DVSN_3", "00", "INQR_DVSN_1", "",
			"CTX_AREA_FK100", "", "CTX_AREA_NK100", "")
		resp, err := callMap(ctx, get, url, nil, c.kisHeaders(token, appKey, appSecret, "TTTC8001R")...)
		if err != nil {
			return nil, err
		}
		return ParseKISTransactions(resp)
	}()
	if err != nil {
		slog.Error("[KisInvestClient] 거래내역 조회 실패", "err", err)
		return []Transaction{}, nil
	}
	return txs, nil
}

// PlaceOrder answers a mock result once a token comes back. A key without an account number
// failed outside the client's try block in Java (a 500), and still does.
func (c *KISClient) PlaceOrder(ctx context.Context, appKey, appSecret string, accountNo, stockCode, orderType, _ *string,
	quantity int64, price *jv.Decimal) (OrderResult, error) {
	token := c.token(ctx, appKey, appSecret)
	if token == "" {
		return failedOrder("토큰 발급 실패"), nil
	}
	if accountNo == nil {
		return OrderResult{}, errNullAccount
	}
	trID := "TTTC0801U"
	if orderType != nil && *orderType == "BUY" {
		trID = "TTTC0802U"
	}
	slog.Info("[KisInvestClient] 주문 API 호출 (모의)", "trId", trID, "stockCode", strOr(stockCode), "quantity", quantity,
		"price", decText(price))
	return mockOrder(KIS), nil
}

// ParseKISBalance reads inquire-balance: output1 holds the positions, output2[0] the totals.
// KIS gives no currency, KRW evaluation or domestic/foreign split, so those stay null.
func ParseKISBalance(raw map[string]any) (Balance, error) {
	if raw == nil {
		return kisEmptyBalance(), nil
	}
	output1, err := array(raw["output1"])
	if err != nil {
		return Balance{}, err
	}
	output2, err := array(raw["output2"])
	if err != nil {
		return Balance{}, err
	}
	positions := []Position{}
	for _, x := range output1 {
		item, err := entry(x)
		if err != nil {
			return Balance{}, err
		}
		positions = append(positions, Position{
			StockCode:        jv.Text(item["pdno"]),
			StockName:        str(jv.Text(item["prdt_name"])),
			Market:           str("KRX"),
			Quantity:         jv.ToLong(item["hldg_qty"]),
			AvgPrice:         dec(jv.ToDecimal(item["pchs_avg_pric"])),
			CurrentPrice:     dec(jv.ToDecimal(item["prpr"])),
			EvaluationAmount: dec(jv.ToDecimal(item["evlu_amt"])),
			ProfitAmount:     dec(jv.ToDecimal(item["evlu_pfls_amt"])),
			ProfitRate:       dec(jv.ToDecimal(item["evlu_pfls_rt"])),
		})
	}
	summary := map[string]any{}
	if len(output2) > 0 {
		if summary, err = entry(output2[0]); err != nil {
			return Balance{}, err
		}
	}
	return Balance{
		TotalEvaluationAmount: dec(jv.ToDecimal(summary["scts_evlu_amt"])),
		TotalPurchaseAmount:   dec(jv.ToDecimal(summary["pchs_amt_smtl_amt"])),
		TotalProfitAmount:     dec(jv.ToDecimal(summary["evlu_pfls_smtl_amt"])),
		TotalProfitRate:       dec(jv.ToDecimal(summary["asst_icdc_erng_rt"])),
		Positions:             positions,
	}, nil
}

// ParseKISTransactions reads inquire-daily-ccld. One unreadable order date failed the whole
// list in Java, so it does here. Fee reads ctac_tlif_no, as the Java client did.
func ParseKISTransactions(raw map[string]any) ([]Transaction, error) {
	if raw == nil {
		return []Transaction{}, nil
	}
	output1, err := array(raw["output1"])
	if err != nil || output1 == nil {
		return []Transaction{}, err
	}
	out := []Transaction{}
	for _, x := range output1 {
		item, err := entry(x)
		if err != nil {
			return nil, err
		}
		d, err := time.Parse("20060102", jv.Text(item["ord_dt"]))
		if err != nil {
			return nil, err
		}
		tradeType := "SELL"
		if jv.Text(item["sll_buy_dvsn_cd"]) == "02" {
			tradeType = "BUY"
		}
		out = append(out, Transaction{
			TradeDate: d.Format(time.DateOnly),
			StockCode: jv.Text(item["pdno"]),
			StockName: str(jv.Text(item["prdt_name"])),
			TradeType: tradeType,
			Quantity:  jv.ToLong(item["tot_ccld_qty"]),
			Price:     dec(jv.ToDecimal(item["avg_prvs"])),
			Amount:    dec(jv.ToDecimal(item["tot_ccld_amt"])),
			Fee:       dec(jv.ToDecimal(item["ctac_tlif_no"])),
		})
	}
	return out, nil
}

// kisEmptyBalance sets only the four totals, as KIS's own emptyBalance did.
func kisEmptyBalance() Balance {
	z := func() *jv.Decimal { return jv.Zero().Ptr() }
	return Balance{TotalEvaluationAmount: z(), TotalPurchaseAmount: z(), TotalProfitAmount: z(), TotalProfitRate: z(),
		Positions: []Position{}}
}
