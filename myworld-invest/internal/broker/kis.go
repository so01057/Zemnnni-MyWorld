package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/httpx"
	"github.com/so01057/Zemnnni-MyWorld/myworld-invest/internal/jv"
)

// KISClient is KisInvestClient (domestic stocks only). It uses fixed paths rather than the
// config table. KIS issues a token at most once a minute per key, so a token is reused until
// an hour before it expires instead of asked for on every call.
type KISClient struct {
	base   string
	tokens tokenCache
}

// kisReissueGap is KIS's limit of one token a minute per key.
const kisReissueGap = time.Minute

func NewKISClient(baseURL string) *KISClient {
	return &KISClient{base: baseURL, tokens: tokenCache{minReissue: kisReissueGap}}
}

func (c *KISClient) Code() string { return KIS }

// Forget drops the token cached for this pair of app key and secret.
func (c *KISClient) Forget(appKey, appSecret string) { c.tokens.forget(pairOf(appKey, appSecret)) }

// errNullAccount is a key with no account number.
var errNullAccount = errors.New("[KisInvestClient] account number is null")

// token reuses the cached token. A token KIS rejected right after issuing it is not asked for
// again within a minute; that answer is an auth failure.
func (c *KISClient) token(ctx context.Context, appKey, appSecret string) (string, error) {
	t, err := c.tokens.obtain(ctx, pairOf(appKey, appSecret),
		func(ctx context.Context) (string, time.Time, error) { return c.issue(ctx, appKey, appSecret) })
	if errors.Is(err, errReissueTooSoon) {
		return "", c.fail(ctx, stepIssue, apiError(KIS, stepIssue, FailAuth, "재발급 최소 간격(1분) 전"))
	}
	return t, waited(KIS, err)
}

func (c *KISClient) issue(ctx context.Context, appKey, appSecret string) (string, time.Time, error) {
	resp, err := callMap(ctx, post, c.base+"/oauth2/tokenP",
		jsonBody(map[string]string{"grant_type": "client_credentials", "appkey": appKey, "appsecret": appSecret}),
		tossJSON...)
	if err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	if err := kisResult(stepIssue, resp); err != nil {
		return "", time.Time{}, c.fail(ctx, stepIssue, err)
	}
	t, _ := resp["access_token"].(string)
	if t == "" {
		return "", time.Time{}, c.fail(ctx, stepIssue, apiError(KIS, stepIssue, FailAuth, "access_token 없음"))
	}
	expiresIn := int64(86400)
	if n, err := strconv.ParseInt(jv.ToString(resp["expires_in"]), 10, 64); err == nil && n > 0 {
		expiresIn = n
	}
	life := expiresIn - 3600
	if life < 30 {
		life = 30
	}
	slog.InfoContext(ctx, "[KisInvestClient] 토큰 발급 완료", "expiresIn", expiresIn)
	return t, time.Now().Add(time.Duration(life) * time.Second), nil
}

// kisResult reads KIS's own result code: an answer with rt_cd other than "0" failed even on
// HTTP 200. EGW gateway codes are key and token problems, except the rate limits.
func kisResult(step string, resp map[string]any) error {
	cd := jv.Text(resp["rt_cd"])
	if cd == "" || cd == "0" {
		return nil
	}
	msg := jv.Text(resp["msg_cd"])
	kind := FailResponse
	switch {
	case msg == "EGW00201" || msg == "EGW00133":
		kind = FailUnavailable
	case strings.HasPrefix(msg, "EGW"):
		kind = FailAuth
	}
	return apiError(KIS, step, kind, "rt_cd="+cd+" msg_cd="+msg)
}

// kisTokenRefused reads an HTTP 5xx answer: KIS also refuses an expired (EGW00123) or invalid
// (EGW00121) token that way, which is a token rejection rather than KIS being down. The detail
// keeps only the status and msg_cd.
func kisTokenRefused(step string, err error) *APIError {
	var st *httpx.StatusError
	if !errors.As(err, &st) || st.Status < 500 {
		return nil
	}
	var body struct {
		MsgCd string `json:"msg_cd"`
	}
	if json.Unmarshal([]byte(st.Body), &body) != nil {
		return nil
	}
	if body.MsgCd != "EGW00123" && body.MsgCd != "EGW00121" {
		return nil
	}
	return apiError(KIS, step, FailAuth, fmt.Sprintf("HTTP %d msg_cd=%s", st.Status, body.MsgCd))
}

func (c *KISClient) fail(ctx context.Context, step string, err error) *APIError {
	e := kisTokenRefused(step, err)
	if e == nil {
		e = classify(KIS, step, err)
	}
	slog.ErrorContext(ctx, "[KisInvestClient] 증권사 호출 실패", append([]any{"step", step}, failAttrs(e, err)...)...)
	return e
}

func (c *KISClient) kisHeaders(token, appKey, appSecret, trID string) []string {
	return headers(tossJSON, []string{"authorization", "Bearer " + token, "appkey", appKey, "appsecret", appSecret, "tr_id", trID})
}

// FetchBalance fails on a token or balance failure; a balance answer with no output1 rows is a
// real empty account.
func (c *KISClient) FetchBalance(ctx context.Context, appKey, appSecret string, accountNo *string) (Balance, error) {
	if accountNo == nil {
		if _, err := c.token(ctx, appKey, appSecret); err != nil {
			return Balance{}, err
		}
		return Balance{}, c.fail(ctx, stepBalance, errNullAccount)
	}
	return withToken(ctx, &c.tokens, pairOf(appKey, appSecret), "[KisInvestClient]",
		func() (string, error) { return c.token(ctx, appKey, appSecret) },
		func(token string) (Balance, error) { return c.balance(ctx, token, appKey, appSecret, *accountNo) })
}

func (c *KISClient) balance(ctx context.Context, token, appKey, appSecret, accountNo string) (Balance, error) {
	cano, prdt := splitAccount(accountNo)
	url := c.base + "/uapi/domestic-stock/v1/trading/inquire-balance?" + jv.Query(
		"CANO", cano, "ACNT_PRDT_CD", prdt, "AFHR_FLPR_YN", "N", "OFL_YN", "", "INQR_DVSN", "02", "UNPR_DVSN", "01",
		"FUND_STTL_ICLD_YN", "N", "FNCG_AMT_AUTO_RDPT_YN", "N", "PRCS_DVSN", "01", "CTX_AREA_FK100", "", "CTX_AREA_NK100", "")
	resp, err := callMap(ctx, get, url, nil, c.kisHeaders(token, appKey, appSecret, "TTTC8434R")...)
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	if resp == nil {
		return Balance{}, c.fail(ctx, stepBalance, errShape)
	}
	if err := kisResult(stepBalance, resp); err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	b, err := ParseKISBalance(resp)
	if err != nil {
		return Balance{}, c.fail(ctx, stepBalance, err)
	}
	return b, nil
}

// FetchTransactions stays lenient: a failure logs and gives no trades.
func (c *KISClient) FetchTransactions(ctx context.Context, appKey, appSecret string, accountNo *string) ([]Transaction, error) {
	txs, err := withToken(ctx, &c.tokens, pairOf(appKey, appSecret), "[KisInvestClient]",
		func() (string, error) { return c.token(ctx, appKey, appSecret) },
		func(token string) ([]Transaction, error) {
			return c.transactions(ctx, token, appKey, appSecret, accountNo)
		})
	if err != nil {
		return []Transaction{}, nil
	}
	return txs, nil
}

func (c *KISClient) transactions(ctx context.Context, token, appKey, appSecret string, accountNo *string) ([]Transaction, error) {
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
		if err := kisResult("거래내역 조회", resp); err != nil {
			return nil, err
		}
		return ParseKISTransactions(resp)
	}()
	if err != nil {
		return nil, c.fail(ctx, "거래내역 조회", err)
	}
	return txs, nil
}

// PlaceOrder answers a mock result once a token comes back. A key without an account number
// failed outside the client's try block in Java (a 500), and still does.
func (c *KISClient) PlaceOrder(ctx context.Context, appKey, appSecret string, accountNo, stockCode, orderType, _ *string,
	quantity int64, price *jv.Decimal) (OrderResult, error) {
	if _, err := c.token(ctx, appKey, appSecret); err != nil {
		return failedOrder(UserMessage(err)), nil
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
			Quantity:         jv.FromInt(jv.ToLong(item["hldg_qty"])),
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
