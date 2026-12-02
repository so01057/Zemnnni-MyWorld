/**
 * @작성자 : jaemin.shin
 * @파일명 : KisInvestClient
 * @작성일 : 2026-06-15
 * @설명 : 한국투자증권 Open API 클라이언트
 *         API 문서: https://apiportal.koreainvestment.com
 */
package com.zemnnni.invest.global.integration.kis;

import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerOrderResult;
import com.zemnnni.invest.global.integration.dto.BrokerPosition;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;
import com.zemnnni.invest.global.constants.BrokerCode;
import com.zemnnni.invest.global.util.ExternalValues;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.stereotype.Component;
import org.springframework.web.reactive.function.client.WebClient;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.Collections;
import java.util.List;
import java.util.Map;

@Slf4j
@Component
public class KisInvestClient implements BrokerClient {

    private final WebClient webClient;

    public KisInvestClient(@Qualifier("kisWebClient") WebClient webClient) {
        this.webClient = webClient;
    }

    @Override
    public String getBrokerCode() {
        return BrokerCode.KIS.value();
    }

    /* KIS OAuth2 액세스 토큰 발급 */
    private String fetchAccessToken(String appKey, String appSecret) {
        try {
            Map<?, ?> response = webClient.post()
                    .uri("/oauth2/tokenP")
                    .bodyValue(Map.of(
                            "grant_type", "client_credentials",
                            "appkey", appKey,
                            "appsecret", appSecret
                    ))
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();
            return response != null ? (String) response.get("access_token") : null;
        } catch (Exception e) {
            log.error("[KisInvestClient] 토큰 발급 실패: {}", e.getMessage());
            return null;
        }
    }

    @Override
    public BrokerBalance fetchBalance(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return emptyBalance();
        try {
            /* 계좌번호: 앞 8자리 + 뒤 2자리 분리 */
            String acntNo = accountNo.length() >= 10 ? accountNo.substring(0, 8) : accountNo;
            String acntPrdtCd = accountNo.length() >= 10 ? accountNo.substring(8, 10) : "01";

            Map<?, ?> response = webClient.get()
                    .uri(uriBuilder -> uriBuilder
                            .path("/uapi/domestic-stock/v1/trading/inquire-balance")
                            .queryParam("CANO", acntNo)
                            .queryParam("ACNT_PRDT_CD", acntPrdtCd)
                            .queryParam("AFHR_FLPR_YN", "N")
                            .queryParam("OFL_YN", "")
                            .queryParam("INQR_DVSN", "02")
                            .queryParam("UNPR_DVSN", "01")
                            .queryParam("FUND_STTL_ICLD_YN", "N")
                            .queryParam("FNCG_AMT_AUTO_RDPT_YN", "N")
                            .queryParam("PRCS_DVSN", "01")
                            .queryParam("CTX_AREA_FK100", "")
                            .queryParam("CTX_AREA_NK100", "")
                            .build())
                    .header("authorization", "Bearer " + token)
                    .header("appkey", appKey)
                    .header("appsecret", appSecret)
                    .header("tr_id", "TTTC8434R")
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();
            return parseKisBalance(response);
        } catch (Exception e) {
            log.error("[KisInvestClient] 잔고 조회 실패: {}", e.getMessage());
            return emptyBalance();
        }
    }

    @Override
    public List<BrokerTransaction> fetchTransactions(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return Collections.emptyList();
        try {
            String acntNo = accountNo.length() >= 10 ? accountNo.substring(0, 8) : accountNo;
            String acntPrdtCd = accountNo.length() >= 10 ? accountNo.substring(8, 10) : "01";
            String fromDate = LocalDate.now().minusDays(30).toString().replace("-", "");
            String toDate = LocalDate.now().toString().replace("-", "");

            Map<?, ?> response = webClient.get()
                    .uri(uriBuilder -> uriBuilder
                            .path("/uapi/domestic-stock/v1/trading/inquire-daily-ccld")
                            .queryParam("CANO", acntNo)
                            .queryParam("ACNT_PRDT_CD", acntPrdtCd)
                            .queryParam("INQR_STRT_DT", fromDate)
                            .queryParam("INQR_END_DT", toDate)
                            .queryParam("SLL_BUY_DVSN_CD", "00")
                            .queryParam("INQR_DVSN", "00")
                            .queryParam("PDNO", "")
                            .queryParam("CCLD_DVSN", "01")
                            .queryParam("ORD_GNO_BRNO", "")
                            .queryParam("ODNO", "")
                            .queryParam("INQR_DVSN_3", "00")
                            .queryParam("INQR_DVSN_1", "")
                            .queryParam("CTX_AREA_FK100", "")
                            .queryParam("CTX_AREA_NK100", "")
                            .build())
                    .header("authorization", "Bearer " + token)
                    .header("appkey", appKey)
                    .header("appsecret", appSecret)
                    .header("tr_id", "TTTC8001R")
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();
            return parseKisTransactions(response);
        } catch (Exception e) {
            log.error("[KisInvestClient] 거래내역 조회 실패: {}", e.getMessage());
            return Collections.emptyList();
        }
    }

    /* ──────────────────────────────────────────────────────────────
       주문 실행 (POST /uapi/domestic-stock/v1/trading/order-cash)
       TR_ID: TTTC0802U(매수) | TTTC0801U(매도)
       ────────────────────────────────────────────────────────────── */
    @Override
    public BrokerOrderResult placeOrder(String appKey, String appSecret, String accountNo,
                                        String stockCode, String orderType,
                                        String priceType, long quantity, java.math.BigDecimal price) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) {
            return BrokerOrderResult.builder().status("FAILED").message("토큰 발급 실패").build();
        }

        String acntNo     = accountNo.length() >= 10 ? accountNo.substring(0, 8) : accountNo;
        String acntPrdtCd = accountNo.length() >= 10 ? accountNo.substring(8, 10) : "01";
        String trId       = "BUY".equals(orderType) ? "TTTC0802U" : "TTTC0801U";
        String ordDvsn    = "MARKET".equals(priceType) ? "01" : "00"; /* 00:지정가, 01:시장가 */

        /* TODO: 실제 거래 활성화 시 아래 주석 해제
        Map<?, ?> response = webClient.post()
                .uri("/uapi/domestic-stock/v1/trading/order-cash")
                .header("authorization", "Bearer " + token)
                .header("appkey",    appKey)
                .header("appsecret", appSecret)
                .header("tr_id",     trId)
                .bodyValue(Map.of(
                        "CANO",       acntNo,
                        "ACNT_PRDT_CD", acntPrdtCd,
                        "PDNO",       stockCode,
                        "ORD_DVSN",   ordDvsn,
                        "ORD_QTY",    String.valueOf(quantity),
                        "ORD_UNPR",   price.toPlainString()
                ))
                .retrieve()
                .bodyToMono(Map.class)
                .block();
        Map<?,?> out = response != null ? (Map<?,?>) response.get("output") : null;
        String ordNo = out != null ? ExternalValues.text(out.get("ODNO")) : "";
        return BrokerOrderResult.builder().orderId(ordNo).status("SUBMITTED").message("주문 접수 완료").build();
        */

        log.info("[KisInvestClient] 주문 API 호출 (모의) — TR_ID: {}, {}, {}주, {}원", trId, stockCode, quantity, price);
        return BrokerOrderResult.builder()
                .orderId("MOCK-KIS-" + System.currentTimeMillis())
                .status("MOCK")
                .message("모의 주문 처리됨 (실제 거래 비활성)")
                .build();
    }

    @SuppressWarnings("unchecked")
    private BrokerBalance parseKisBalance(Map<?, ?> raw) {
        if (raw == null) return emptyBalance();
        List<Map<?, ?>> output1 = (List<Map<?, ?>>) raw.get("output1");
        List<Map<?, ?>> output2 = (List<Map<?, ?>>) raw.get("output2");

        List<BrokerPosition> positions = output1 == null ? List.of() :
                output1.stream().map(item -> BrokerPosition.builder()
                        .stockCode(ExternalValues.text(item.get("pdno")))
                        .stockName(ExternalValues.text(item.get("prdt_name")))
                        .market("KRX")
                        .quantity(ExternalValues.toLong(item.get("hldg_qty")))
                        .avgPrice(ExternalValues.toBigDecimal(item.get("pchs_avg_pric")))
                        .currentPrice(ExternalValues.toBigDecimal(item.get("prpr")))
                        .evaluationAmount(ExternalValues.toBigDecimal(item.get("evlu_amt")))
                        .profitAmount(ExternalValues.toBigDecimal(item.get("evlu_pfls_amt")))
                        .profitRate(ExternalValues.toBigDecimal(item.get("evlu_pfls_rt")))
                        .build()).toList();

        Map<?, ?> summary = output2 != null && !output2.isEmpty() ? output2.get(0) : Map.of();
        BigDecimal stocksEvlu = ExternalValues.toBigDecimal(summary.get("scts_evlu_amt"));

        return BrokerBalance.builder()
                .totalEvaluationAmount(stocksEvlu)
                .totalPurchaseAmount(ExternalValues.toBigDecimal(summary.get("pchs_amt_smtl_amt")))
                .totalProfitAmount(ExternalValues.toBigDecimal(summary.get("evlu_pfls_smtl_amt")))
                .totalProfitRate(ExternalValues.toBigDecimal(summary.get("asst_icdc_erng_rt")))
                .positions(positions)
                .build();
    }

    @SuppressWarnings("unchecked")
    private List<BrokerTransaction> parseKisTransactions(Map<?, ?> raw) {
        if (raw == null) return Collections.emptyList();
        List<Map<?, ?>> output1 = (List<Map<?, ?>>) raw.get("output1");
        if (output1 == null) return Collections.emptyList();
        return output1.stream().map(item -> BrokerTransaction.builder()
                .tradeDate(LocalDate.parse(ExternalValues.text(item.get("ord_dt")), java.time.format.DateTimeFormatter.ofPattern("yyyyMMdd")))
                .stockCode(ExternalValues.text(item.get("pdno")))
                .stockName(ExternalValues.text(item.get("prdt_name")))
                .tradeType("02".equals(ExternalValues.text(item.get("sll_buy_dvsn_cd"))) ? "BUY" : "SELL")
                .quantity(ExternalValues.toLong(item.get("tot_ccld_qty")))
                .price(ExternalValues.toBigDecimal(item.get("avg_prvs")))
                .amount(ExternalValues.toBigDecimal(item.get("tot_ccld_amt")))
                .fee(ExternalValues.toBigDecimal(item.get("ctac_tlif_no")))
                .build()).toList();
    }

    private BrokerBalance emptyBalance() {
        return BrokerBalance.builder()
                .totalEvaluationAmount(BigDecimal.ZERO)
                .totalPurchaseAmount(BigDecimal.ZERO)
                .totalProfitAmount(BigDecimal.ZERO)
                .totalProfitRate(BigDecimal.ZERO)
                .positions(Collections.emptyList())
                .build();
    }
}
