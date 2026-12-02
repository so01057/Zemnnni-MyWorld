/**
 * @작성자 : jaemin.shin
 * @파일명 : KiwoomInvestClient
 * @작성일 : 2026-06-19
 * @설명 : 키움증권 REST API 클라이언트
 *
 *         흐름: POST /oauth2/token → POST /api/dostk/acnt (api-id: kt00018) 잔고+보유종목
 *              → POST /api/dostk/acnt (api-id: kt00007) 체결내역
 *
 *         주의:
 *           - 토큰 응답 필드명: token (access_token 아님)
 *           - 토큰 만료: expires_dt "YYYYMMDDHHMMSS" 문자열
 *           - 모든 API: POST /api/dostk/acnt + 헤더 api-id 로 TR 구분
 *           - 숫자 응답: 0-padding 15자리 부호 포함 문자열 → 파싱 시 trim 필요
 *           - 종목코드: 접두어 1자리(A:주식/J:ELW/Q:ETN) + 6자리 → 접두어 제거
 */
package com.zemnnni.invest.global.integration.kiwoom;

import com.zemnnni.invest.global.constants.BrokerCode;
import com.zemnnni.invest.global.constants.Currency;
import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerOrderResult;
import com.zemnnni.invest.global.integration.dto.BrokerPosition;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;
import com.zemnnni.invest.global.util.ExternalValues;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.stereotype.Component;
import org.springframework.web.reactive.function.client.WebClient;

import java.math.BigDecimal;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Slf4j
@Component
public class KiwoomInvestClient implements BrokerClient {

    private static final String ACNT_URL   = "/api/dostk/acnt";
    private static final String TOKEN_URL  = "/oauth2/token";
    private static final DateTimeFormatter EXPIRES_FMT = DateTimeFormatter.ofPattern("yyyyMMddHHmmss");

    private final WebClient webClient;
    private final ConcurrentHashMap<String, CachedToken> tokenCache = new ConcurrentHashMap<>();

    private static final class CachedToken {
        final String value;
        final Instant expiresAt;
        CachedToken(String value, Instant expiresAt) {
            this.value = value;
            /* 만료 60초 전에 갱신 */
            this.expiresAt = expiresAt.minusSeconds(60);
        }
        boolean isValid() { return Instant.now().isBefore(expiresAt); }
    }

    public KiwoomInvestClient(@Qualifier("kiwoomWebClient") WebClient webClient) {
        this.webClient = webClient;
    }

    @Override
    public String getBrokerCode() {
        return BrokerCode.KIWOOM.value();
    }

    /* ──────────────────────────────────────────────────────────────
       OAuth2 토큰 발급
       POST /oauth2/token
       Body: { grant_type, appkey, secretkey }
       Response: { token, expires_dt("YYYYMMDDHHMMSS"), token_type, return_code, return_msg }
       ────────────────────────────────────────────────────────────── */
    private String fetchAccessToken(String appKey, String appSecret) {
        CachedToken cached = tokenCache.get(appKey);
        if (cached != null && cached.isValid()) {
            return cached.value;
        }
        try {
            Map<?, ?> response = webClient.post()
                    .uri(TOKEN_URL)
                    .bodyValue(Map.of(
                            "grant_type", "client_credentials",
                            "appkey",     appKey,
                            "secretkey",  appSecret
                    ))
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            if (response == null) return null;
            String token = ExternalValues.text(response.get("token"));
            if (token.isBlank()) return null;

            String expiresDt = ExternalValues.text(response.get("expires_dt"));
            Instant expiresAt = parseExpiresDt(expiresDt);
            tokenCache.put(appKey, new CachedToken(token, expiresAt));
            log.info("[KiwoomInvestClient] 토큰 발급 완료 (만료: {})", expiresDt);
            return token;
        } catch (Exception e) {
            log.error("[KiwoomInvestClient] 토큰 발급 실패: {}", e.getMessage());
            return null;
        }
    }

    /* ──────────────────────────────────────────────────────────────
       계좌 잔고 + 보유종목 조회
       POST /api/dostk/acnt, api-id: kt00018
       Body: { qry_tp: "1"(합산), dmst_stex_tp: "KRX" }
       ────────────────────────────────────────────────────────────── */
    @Override
    @SuppressWarnings("unchecked")
    public BrokerBalance fetchBalance(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return emptyBalance();
        try {
            Map<?, ?> response = webClient.post()
                    .uri(ACNT_URL)
                    .header("api-id",        "kt00018")
                    .header("authorization", "Bearer " + token)
                    .bodyValue(Map.of("qry_tp", "1", "dmst_stex_tp", "KRX"))
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            return parseBalance(response);
        } catch (Exception e) {
            log.error("[KiwoomInvestClient] 잔고 조회 실패: {}", e.getMessage());
            return emptyBalance();
        }
    }

    /* ──────────────────────────────────────────────────────────────
       체결내역 조회
       POST /api/dostk/acnt, api-id: kt00007
       Body: { qry_tp: "4"(체결내역만), stk_bond_tp: "1"(주식), sell_tp: "0"(전체),
               stk_cd: "", fr_ord_no: "", dmst_stex_tp: "KRX" }
       ────────────────────────────────────────────────────────────── */
    @Override
    @SuppressWarnings("unchecked")
    public List<BrokerTransaction> fetchTransactions(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return Collections.emptyList();
        try {
            Map<?, ?> response = webClient.post()
                    .uri(ACNT_URL)
                    .header("api-id",        "kt00007")
                    .header("authorization", "Bearer " + token)
                    .bodyValue(Map.of(
                            "ord_dt",       LocalDate.now().format(DateTimeFormatter.ofPattern("yyyyMMdd")),
                            "qry_tp",       "4",
                            "stk_bond_tp",  "1",
                            "sell_tp",      "0",
                            "stk_cd",       "",
                            "fr_ord_no",    "",
                            "dmst_stex_tp", "KRX"
                    ))
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            return parseTransactions(response);
        } catch (Exception e) {
            log.error("[KiwoomInvestClient] 체결내역 조회 실패: {}", e.getMessage());
            return Collections.emptyList();
        }
    }

    /* ──────────────────────────────────────────────────────────────
       주문 실행 (POST /api/dostk/ordr, api-id: kt10000)
       sell_tp: "1"(매도) | "2"(매수), ord_tp: "00"(지정가) | "03"(시장가)
       ────────────────────────────────────────────────────────────── */
    @Override
    public BrokerOrderResult placeOrder(String appKey, String appSecret, String accountNo,
                                        String stockCode, String orderType,
                                        String priceType, long quantity, java.math.BigDecimal price) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) {
            return BrokerOrderResult.builder().status("FAILED").message("토큰 발급 실패").build();
        }

        String sellTp = "BUY".equals(orderType) ? "2" : "1";
        String ordTp  = "MARKET".equals(priceType) ? "03" : "00"; /* 00:지정가, 03:시장가 */

        /* TODO: 실제 거래 활성화 시 아래 주석 해제
        Map<?, ?> response = webClient.post()
                .uri("/api/dostk/ordr")
                .header("api-id",        "kt10000")
                .header("authorization", "Bearer " + token)
                .bodyValue(Map.of(
                        "stk_cd",    stockCode,
                        "sell_tp",   sellTp,
                        "ord_tp",    ordTp,
                        "ord_qty",   String.valueOf(quantity),
                        "ord_uv",    price.toPlainString(),
                        "dmst_stex_tp", "KRX"
                ))
                .retrieve()
                .bodyToMono(Map.class)
                .block();
        String ordNo = response != null ? ExternalValues.text(response.get("ord_no")) : "";
        return BrokerOrderResult.builder().orderId(ordNo).status("SUBMITTED").message("주문 접수 완료").build();
        */

        log.info("[KiwoomInvestClient] 주문 API 호출 (모의) — {}, {}, {}주, {}원", stockCode, orderType, quantity, price);
        return BrokerOrderResult.builder()
                .orderId("MOCK-KIWOOM-" + System.currentTimeMillis())
                .status("MOCK")
                .message("모의 주문 처리됨 (실제 거래 비활성)")
                .build();
    }

    /* ── 파싱: kt00018 계좌평가잔고내역 ─────────────────────────── */
    @SuppressWarnings("unchecked")
    private BrokerBalance parseBalance(Map<?, ?> raw) {
        if (raw == null) return emptyBalance();

        BigDecimal totalPurchase = parsePaddedNum(raw.get("tot_pur_amt"));
        BigDecimal totalEval     = parsePaddedNum(raw.get("tot_evlt_amt"));
        BigDecimal totalProfit   = parsePaddedNum(raw.get("tot_evlt_pl"));
        BigDecimal profitRate    = parsePaddedNum(raw.get("tot_prft_rt"));

        List<?> rawItems = (List<?>) raw.get("acnt_evlt_remn_indv_tot");
        if (rawItems == null) rawItems = List.of();

        List<BrokerPosition> positions = rawItems.stream().map(o -> {
            Map<?, ?> item = (Map<?, ?>) o;
            /* 종목코드: 접두어(A/J/Q) 1자리 제거 */
            String rawCode = ExternalValues.text(item.get("stk_cd"));
            String stockCode = rawCode.length() > 1 ? rawCode.substring(1) : rawCode;

            return BrokerPosition.builder()
                    .stockCode(stockCode)
                    .stockName(ExternalValues.text(item.get("stk_nm")))
                    .market("KRX")
                    .currency(Currency.KRW.value())
                    .quantity(parsePaddedNum(item.get("rmnd_qty")).longValue())
                    .avgPrice(parsePaddedNum(item.get("pur_pric")))
                    .currentPrice(parsePaddedNum(item.get("cur_prc")))
                    .evaluationAmount(parsePaddedNum(item.get("evlt_amt")))
                    .evaluationAmountKrw(parsePaddedNum(item.get("evlt_amt")))
                    .profitAmount(parsePaddedNum(item.get("evltv_prft")))
                    .profitRate(parsePaddedNum(item.get("prft_rt")))
                    .build();
        }).toList();

        log.info("[KiwoomInvestClient] 잔고 파싱 완료 — 총평가: {}원, 수익률: {}%, 종목 수: {}",
                totalEval, profitRate, positions.size());

        return BrokerBalance.builder()
                .totalEvaluationAmount(totalEval)
                .totalPurchaseAmount(totalPurchase)
                .totalProfitAmount(totalProfit)
                .totalProfitRate(profitRate)
                .domesticEvaluationKrw(totalEval)
                .domesticPurchaseKrw(totalPurchase)
                .foreignEvaluationUsd(BigDecimal.ZERO)
                .foreignEvaluationKrw(BigDecimal.ZERO)
                .foreignPurchaseKrw(BigDecimal.ZERO)
                .usdKrwRate(BigDecimal.ZERO)
                .positions(positions)
                .build();
    }

    /* ── 파싱: kt00007 계좌별주문체결내역 ───────────────────────── */
    @SuppressWarnings("unchecked")
    private List<BrokerTransaction> parseTransactions(Map<?, ?> raw) {
        if (raw == null) return Collections.emptyList();
        List<?> rawItems = (List<?>) raw.get("acnt_ord_cntr_prps_dtl");
        if (rawItems == null) return Collections.emptyList();

        return rawItems.stream().map(o -> {
            Map<?, ?> item = (Map<?, ?>) o;
            String rawCode = ExternalValues.text(item.get("stk_cd"));
            String stockCode = rawCode.length() > 1 ? rawCode.substring(1) : rawCode;

            /* trde_tp: "매수"/"매도" 문자열 */
            String trdeType = ExternalValues.text(item.get("trde_tp")).contains("매수") ? "BUY" : "SELL";

            long qty    = parsePaddedNum(item.get("cntr_qty")).longValue();
            BigDecimal price  = parsePaddedNum(item.get("cntr_uv"));
            BigDecimal amount = price.multiply(BigDecimal.valueOf(qty));

            return BrokerTransaction.builder()
                    .tradeDate(LocalDate.now())
                    .stockCode(stockCode)
                    .stockName(ExternalValues.text(item.get("stk_nm")))
                    .tradeType(trdeType)
                    .currency(Currency.KRW.value())
                    .quantity(qty)
                    .price(price)
                    .amount(amount)
                    .fee(BigDecimal.ZERO)
                    .build();
        }).toList();
    }

    /* ── 헬퍼 ───────────────────────────────────────────────────── */

    /* 0-padding 부호 포함 숫자 문자열 → BigDecimal
       예: "000000017598258" → 17598258, "+0001536.40" → 1536.40 */
    private BigDecimal parsePaddedNum(Object val) {
        if (val == null) return BigDecimal.ZERO;
        String s = val.toString().trim();
        if (s.isBlank()) return BigDecimal.ZERO;
        try {
            return new BigDecimal(s.replace(",", ""));
        } catch (Exception e) {
            return BigDecimal.ZERO;
        }
    }

    /* expires_dt: "YYYYMMDDHHMMSS" → Instant */
    private Instant parseExpiresDt(String expiresDt) {
        try {
            return LocalDateTime.parse(expiresDt, EXPIRES_FMT)
                    .atZone(java.time.ZoneId.of("Asia/Seoul"))
                    .toInstant();
        } catch (Exception e) {
            /* 파싱 실패 시 30분 후 만료로 fallback */
            return Instant.now().plusSeconds(1800);
        }
    }

    private BrokerBalance emptyBalance() {
        return BrokerBalance.builder()
                .totalEvaluationAmount(BigDecimal.ZERO)
                .totalPurchaseAmount(BigDecimal.ZERO)
                .totalProfitAmount(BigDecimal.ZERO)
                .totalProfitRate(BigDecimal.ZERO)
                .domesticEvaluationKrw(BigDecimal.ZERO)
                .domesticPurchaseKrw(BigDecimal.ZERO)
                .foreignEvaluationUsd(BigDecimal.ZERO)
                .foreignEvaluationKrw(BigDecimal.ZERO)
                .foreignPurchaseKrw(BigDecimal.ZERO)
                .usdKrwRate(BigDecimal.ZERO)
                .positions(Collections.emptyList())
                .build();
    }
}
