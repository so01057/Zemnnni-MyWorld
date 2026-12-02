/**
 * @작성자 : jaemin.shin
 * @파일명 : TossInvestClient
 * @작성일 : 2026-06-15
 * @설명 : 토스증권 Open API 클라이언트
 *
 *         흐름: POST /oauth2/token → GET /api/v1/exchange-rate?baseCurrency=USD&quoteCurrency=KRW
 *              → GET /api/v1/accounts → GET /api/v1/holdings → GET /api/v1/orders?status=CLOSED
 *
 *         핵심 구조 (Toss OpenAPI Price 스키마):
 *           Price.krw = 국내(KRW) 거래 종목의 합산만 — 환율 환산 없음
 *           Price.usd = 해외(USD) 거래 종목의 합산만 — 환율 환산 없음
 *         따라서 총합 = krw + usd × rate 로 직접 계산
 *
 *         수익률 주의: profitLoss.rate 는 소수비율 (0.1516 = 15.16%) → ×100 변환 필요
 */
package com.zemnnni.invest.global.integration.toss;

import com.zemnnni.invest.global.cache.BrokerApiConfigCache;
import com.zemnnni.invest.global.constants.BrokerCode;
import com.zemnnni.invest.global.constants.Country;
import com.zemnnni.invest.global.constants.Currency;
import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerOrderResult;
import com.zemnnni.invest.global.integration.dto.BrokerPosition;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.util.LinkedMultiValueMap;
import org.springframework.util.MultiValueMap;
import org.springframework.web.reactive.function.BodyInserters;
import org.springframework.web.reactive.function.client.WebClient;

import com.zemnnni.invest.domain.stock.dto.StockChartResponse;
import com.zemnnni.invest.global.util.ExternalValues;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.OffsetDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Slf4j
@Component
public class TossInvestClient implements BrokerClient {

    private final WebClient webClient;
    private final BrokerApiConfigCache configCache;

    /* OAuth2 토큰 인메모리 캐시 (appKey → 토큰+만료시각)
       SSE 30초 갱신 시 토큰을 매번 재발급하지 않도록 캐싱 */
    private final ConcurrentHashMap<String, CachedToken> tokenCache = new ConcurrentHashMap<>();

    private static final class CachedToken {
        final String value;
        final Instant expiresAt;
        CachedToken(String value, long expiresInSeconds) {
            this.value = value;
            /* 만료 60초 전에 갱신하도록 버퍼 적용 */
            this.expiresAt = Instant.now().plusSeconds(Math.max(expiresInSeconds - 60, 30));
        }
        boolean isValid() { return Instant.now().isBefore(expiresAt); }
    }

    public TossInvestClient(@Qualifier("tossWebClient") WebClient webClient,
                            BrokerApiConfigCache configCache) {
        this.webClient = webClient;
        this.configCache = configCache;
    }

    @Override
    public String getBrokerCode() {
        return BrokerCode.TOSS.value();
    }

    /* ──────────────────────────────────────────────────────────────
       OAuth2 토큰 발급 (POST /oauth2/token)
       Content-Type: application/x-www-form-urlencoded
       캐시 유효 시 API 호출 생략 (SSE 30초 갱신 시 불필요한 토큰 재발급 방지)
       ────────────────────────────────────────────────────────────── */
    private String fetchAccessToken(String appKey, String appSecret) {
        CachedToken cached = tokenCache.get(appKey);
        if (cached != null && cached.isValid()) {
            return cached.value;
        }
        try {
            MultiValueMap<String, String> form = new LinkedMultiValueMap<>();
            form.add("grant_type",    "client_credentials");
            form.add("client_id",     appKey);
            form.add("client_secret", appSecret);

            Map<?, ?> response = webClient.post()
                    .uri(configCache.getPath(BrokerCode.TOSS.value(), "TOKEN"))
                    .contentType(MediaType.APPLICATION_FORM_URLENCODED)
                    .body(BodyInserters.fromFormData(form))
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            if (response == null) return null;
            String token = (String) response.get("access_token");
            if (token == null) return null;

            long expiresIn = 1800L; /* 기본 30분 */
            Object exp = response.get("expires_in");
            if (exp != null) {
                try {
                    expiresIn = Long.parseLong(exp.toString());
                } catch (NumberFormatException e) {
                    /* 만료 시간이 숫자가 아니면 기본 30분으로 둔다 */
                    log.debug("[TossInvestClient] expires_in 해석 실패, 기본값 사용: {}", exp);
                }
            }
            tokenCache.put(appKey, new CachedToken(token, expiresIn));
            log.info("[TossInvestClient] 토큰 발급 완료 (만료: {}초 후)", expiresIn);
            return token;
        } catch (Exception e) {
            log.error("[TossInvestClient] 토큰 발급 실패: {}", e.getMessage());
            return null;
        }
    }

    /* ──────────────────────────────────────────────────────────────
       환율 조회 (GET /api/v1/exchange-rate)
       Required params: baseCurrency=USD, quoteCurrency=KRW
       응답: { result: { rate: "1380.5" } }  — rate 는 1 USD 기준 KRW 금액
       ────────────────────────────────────────────────────────────── */
    @SuppressWarnings("unchecked")
    private BigDecimal fetchExchangeRate(String token) {
        try {
            Map<?, ?> response = webClient.get()
                    .uri(uriBuilder -> uriBuilder
                            .path(configCache.getPath(BrokerCode.TOSS.value(), "EXCHANGE_RATE"))
                            .queryParam("baseCurrency",  Currency.USD.value())
                            .queryParam("quoteCurrency", Currency.KRW.value())
                            .build())
                    .header("Authorization", "Bearer " + token)
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            if (response == null) return BigDecimal.ZERO;
            Map<?, ?> result = (Map<?, ?>) response.get("result");
            if (result == null) return BigDecimal.ZERO;
            BigDecimal rate = ExternalValues.toBigDecimal(result.get("rate"));
            log.info("[TossInvestClient] 환율 조회 성공: 1 USD = {} KRW", rate);
            return rate;
        } catch (Exception e) {
            log.error("[TossInvestClient] 환율 조회 실패: {}", e.getMessage());
            return BigDecimal.ZERO;
        }
    }

    /* ──────────────────────────────────────────────────────────────
       계좌 목록 조회 (GET /api/v1/accounts)
       storedAccountNo 입력 시 API 호출 생략 (Rate Limit 절약)
       ────────────────────────────────────────────────────────────── */
    @SuppressWarnings("unchecked")
    private String fetchAccountSeq(String token, String storedAccountNo) {
        if (storedAccountNo != null && !storedAccountNo.isBlank()) {
            return storedAccountNo;
        }
        try {
            Map<?, ?> response = webClient.get()
                    .uri(configCache.getPath(BrokerCode.TOSS.value(), "ACCOUNTS"))
                    .header("Authorization", "Bearer " + token)
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            if (response == null) return null;
            List<Map<?, ?>> accounts = (List<Map<?, ?>>) response.get("result");
            if (accounts == null || accounts.isEmpty()) return null;
            Object seq = accounts.get(0).get("accountSeq");
            return seq != null ? seq.toString() : null;
        } catch (Exception e) {
            log.error("[TossInvestClient] 계좌 조회 실패: {}", e.getMessage());
            return null;
        }
    }

    /* ──────────────────────────────────────────────────────────────
       보유 주식 조회 (GET /api/v1/holdings)
       흐름: 토큰 발급 → 환율 조회 → accountSeq → holdings 파싱
       ────────────────────────────────────────────────────────────── */
    @Override
    public BrokerBalance fetchBalance(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return emptyBalance();

        BigDecimal usdKrwRate = fetchExchangeRate(token);

        String accountSeq = fetchAccountSeq(token, accountNo);
        if (accountSeq == null) {
            log.warn("[TossInvestClient] accountSeq 조회 실패 — 잔고 조회 생략");
            return emptyBalance();
        }

        try {
            Map<?, ?> response = webClient.get()
                    .uri(configCache.getPath(BrokerCode.TOSS.value(), "HOLDINGS"))
                    .header("Authorization", "Bearer " + token)
                    .header("X-Tossinvest-Account", accountSeq)
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            return parseBalance(response, usdKrwRate);
        } catch (Exception e) {
            log.error("[TossInvestClient] 보유 주식 조회 실패: {}", e.getMessage());
            return emptyBalance();
        }
    }

    /* ──────────────────────────────────────────────────────────────
       거래내역 조회 (GET /api/v1/orders?status=CLOSED)
       ────────────────────────────────────────────────────────────── */
    @Override
    public List<BrokerTransaction> fetchTransactions(String appKey, String appSecret, String accountNo) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return Collections.emptyList();

        String accountSeq = fetchAccountSeq(token, accountNo);
        if (accountSeq == null) return Collections.emptyList();

        try {
            String from = LocalDate.now().minusDays(30).toString();
            String to   = LocalDate.now().toString();

            Map<?, ?> response = webClient.get()
                    .uri(uriBuilder -> uriBuilder
                            .path(configCache.getPath(BrokerCode.TOSS.value(), "ORDERS"))
                            .queryParam("status", "CLOSED")
                            .queryParam("from",   from)
                            .queryParam("to",     to)
                            .queryParam("limit",  100)
                            .build())
                    .header("Authorization", "Bearer " + token)
                    .header("X-Tossinvest-Account", accountSeq)
                    .retrieve()
                    .bodyToMono(Map.class)
                    .block();

            return parseTransactions(response);
        } catch (Exception e) {
            log.error("[TossInvestClient] 거래내역 조회 실패: {}", e.getMessage());
            return Collections.emptyList();
        }
    }

    /* ──────────────────────────────────────────────────────────────
       주문 실행 (POST /api/v1/orders)
       priceType: MARKET(시장가) | LIMIT(지정가)
       ────────────────────────────────────────────────────────────── */
    @Override
    public BrokerOrderResult placeOrder(String appKey, String appSecret, String accountNo,
                                        String stockCode, String orderType,
                                        String priceType, long quantity, java.math.BigDecimal price) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) {
            return BrokerOrderResult.builder().status("FAILED").message("토큰 발급 실패").build();
        }
        String accountSeq = fetchAccountSeq(token, accountNo);
        if (accountSeq == null) {
            return BrokerOrderResult.builder().status("FAILED").message("계좌 조회 실패").build();
        }

        /* TODO: 실제 거래 활성화 시 아래 주석 해제
        Map<?, ?> response = webClient.post()
                .uri("/api/v1/orders")
                .header("Authorization", "Bearer " + token)
                .header("X-Tossinvest-Account", accountSeq)
                .bodyValue(Map.of(
                        "symbol",    stockCode,
                        "side",      "BUY".equals(orderType) ? "BUY" : "SELL",
                        "orderType", "MARKET".equals(priceType) ? "MARKET" : "LIMIT",
                        "quantity",  quantity,
                        "price",     price
                ))
                .retrieve()
                .bodyToMono(Map.class)
                .block();
        String orderId = response != null ? ExternalValues.text(((Map<?,?>) response.get("result")).get("orderId")) : "";
        return BrokerOrderResult.builder().orderId(orderId).status("SUBMITTED").message("주문 접수 완료").build();
        */

        log.info("[TossInvestClient] 주문 API 호출 (모의) — {}, {}, {}주, {}원", stockCode, orderType, quantity, price);
        return BrokerOrderResult.builder()
                .orderId("MOCK-TOSS-" + System.currentTimeMillis())
                .status("MOCK")
                .message("모의 주문 처리됨 (실제 거래 비활성)")
                .build();
    }

    /* ──────────────────────────────────────────────────────────────
       HoldingsOverview 파싱

       Toss Price 스키마 구조:
         { krw: "국내 합산(KRW)", usd: "해외 합산(USD)" } — 환율 환산 없음
       따라서 총합 원화 = krw + usd * rate

       profitLoss.rate = 소수비율 (0.1516 = 15.16%) → × 100 변환

       MarketValue (개별 종목):
         { purchaseAmount, amount, amountAfterCost } — 모두 native currency
       ProfitLoss (개별 종목):
         { amount, rate(소수비율) } — native currency
       ────────────────────────────────────────────────────────────── */
    @SuppressWarnings("unchecked")
    private BrokerBalance parseBalance(Map<?, ?> raw, BigDecimal usdKrwRate) {
        if (raw == null) return emptyBalance();
        Map<?, ?> result = (Map<?, ?>) raw.get("result");
        if (result == null) return emptyBalance();

        boolean hasRate = usdKrwRate.compareTo(BigDecimal.ZERO) > 0;

        /* ── 합계 (Toss 제공, 통화별 분리) ── */
        BigDecimal totalKrwPurchase = nestedKrw(result, "totalPurchaseAmount");
        BigDecimal totalUsdPurchase = nestedUsd(result, "totalPurchaseAmount");

        Map<?, ?> marketValue = (Map<?, ?>) result.get("marketValue");
        BigDecimal totalKrwEval = marketValue != null ? nestedKrw(marketValue, "amount") : BigDecimal.ZERO;
        BigDecimal totalUsdEval = marketValue != null ? nestedUsd(marketValue, "amount") : BigDecimal.ZERO;

        Map<?, ?> pnl = (Map<?, ?>) result.get("profitLoss");
        BigDecimal totalKrwProfit = pnl != null ? nestedKrw(pnl, "amount") : BigDecimal.ZERO;
        BigDecimal totalUsdProfit = pnl != null ? nestedUsd(pnl, "amount") : BigDecimal.ZERO;

        /* profitLoss.rate = 소수비율 (0.1516 = 15.16%) → × 100 */
        BigDecimal overviewProfitRate = pnl != null
                ? ExternalValues.toBigDecimal(pnl.get("rate")).multiply(BigDecimal.valueOf(100))
                : BigDecimal.ZERO;

        /* ── 원화 기준 실제 합계 (국내 + 해외 × 환율) ── */
        BigDecimal trueTotal = hasRate
                ? totalKrwEval.add(toKrw(totalUsdEval, usdKrwRate))
                : totalKrwEval;

        BigDecimal truePurchase = hasRate
                ? totalKrwPurchase.add(toKrw(totalUsdPurchase, usdKrwRate))
                : totalKrwPurchase;

        BigDecimal trueProfit = hasRate
                ? totalKrwProfit.add(toKrw(totalUsdProfit, usdKrwRate))
                : totalKrwProfit;

        /* ── 개별 종목 파싱 + 국내/해외 집계 ── */
        List<Map<?, ?>> items = (List<Map<?, ?>>) result.get("items");
        if (items == null) items = List.of();

        List<BrokerPosition> positions = new ArrayList<>();
        BigDecimal domesticEvalKrw     = BigDecimal.ZERO;
        BigDecimal domesticPurchaseKrw = BigDecimal.ZERO;
        BigDecimal foreignEvalUsd      = BigDecimal.ZERO;
        BigDecimal foreignEvalKrw      = BigDecimal.ZERO;
        BigDecimal foreignPurchaseKrw  = BigDecimal.ZERO;

        for (Map<?, ?> item : items) {
            /* currency 빈 값 방어: marketCountry로 파생 */
            String cur = ExternalValues.text(item.get("currency"));
            if (cur.isEmpty()) {
                cur = Country.KR.value().equals(ExternalValues.text(item.get("marketCountry"))) ? Currency.KRW.value() : Currency.USD.value();
            }

            Map<?, ?> mv = (Map<?, ?>) item.get("marketValue");
            Map<?, ?> pl = (Map<?, ?>) item.get("profitLoss");

            BigDecimal evalAmt    = mv != null ? ExternalValues.toBigDecimal(mv.get("amount"))         : BigDecimal.ZERO;
            BigDecimal purchaseAmt = mv != null ? ExternalValues.toBigDecimal(mv.get("purchaseAmount")) : BigDecimal.ZERO;
            /* profitLoss.rate: 소수비율 → × 100 */
            BigDecimal profitRate = pl != null
                    ? ExternalValues.toBigDecimal(pl.get("rate")).multiply(BigDecimal.valueOf(100))
                    : BigDecimal.ZERO;
            BigDecimal profitAmt  = pl != null ? ExternalValues.toBigDecimal(pl.get("amount")) : BigDecimal.ZERO;

            BigDecimal evalKrw;
            if (Currency.USD.value().equals(cur)) {
                evalKrw = hasRate ? toKrw(evalAmt, usdKrwRate) : BigDecimal.ZERO;
                foreignEvalUsd     = foreignEvalUsd.add(evalAmt);
                foreignEvalKrw     = foreignEvalKrw.add(evalKrw);
                foreignPurchaseKrw = foreignPurchaseKrw.add(hasRate ? toKrw(purchaseAmt, usdKrwRate) : BigDecimal.ZERO);
            } else {
                evalKrw = evalAmt;
                domesticEvalKrw     = domesticEvalKrw.add(evalAmt);
                domesticPurchaseKrw = domesticPurchaseKrw.add(purchaseAmt);
            }

            positions.add(BrokerPosition.builder()
                    .stockCode(ExternalValues.text(item.get("symbol")))
                    .stockName(ExternalValues.text(item.get("name")))
                    .market(ExternalValues.text(item.get("marketCountry")))
                    .currency(cur)
                    .quantity(ExternalValues.toLong(item.get("quantity")))
                    .avgPrice(ExternalValues.toBigDecimal(item.get("averagePurchasePrice")))
                    .currentPrice(ExternalValues.toBigDecimal(item.get("lastPrice")))
                    .evaluationAmount(evalAmt)
                    .evaluationAmountKrw(evalKrw)
                    .profitAmount(profitAmt)
                    .profitRate(profitRate)
                    .build());
        }

        log.info("[TossInvestClient] 파싱 완료 — 총평가(원화): {}원 (국내: {}원 + 해외: {}USD={}원), 환율: {}",
                trueTotal, domesticEvalKrw, foreignEvalUsd, foreignEvalKrw, usdKrwRate);

        return BrokerBalance.builder()
                .totalEvaluationAmount(trueTotal)
                .totalPurchaseAmount(truePurchase)
                .totalProfitAmount(trueProfit)
                .totalProfitRate(overviewProfitRate)
                .domesticEvaluationKrw(domesticEvalKrw)
                .domesticPurchaseKrw(domesticPurchaseKrw)
                .foreignEvaluationUsd(foreignEvalUsd)
                .foreignEvaluationKrw(foreignEvalKrw)
                .foreignPurchaseKrw(foreignPurchaseKrw)
                .usdKrwRate(usdKrwRate)
                .positions(positions)
                .build();
    }

    /* ──────────────────────────────────────────────────────────────
       Orders 파싱 (FILLED 체결 주문만 거래내역으로 사용)
       ────────────────────────────────────────────────────────────── */
    @SuppressWarnings("unchecked")
    private List<BrokerTransaction> parseTransactions(Map<?, ?> raw) {
        if (raw == null) return Collections.emptyList();
        Map<?, ?> result = (Map<?, ?>) raw.get("result");
        if (result == null) return Collections.emptyList();

        List<Map<?, ?>> orders = (List<Map<?, ?>>) result.get("orders");
        if (orders == null) return Collections.emptyList();

        return orders.stream()
                .filter(o -> "FILLED".equalsIgnoreCase(ExternalValues.text(o.get("status"))))
                .map(o -> {
                    Map<?, ?> exec = (Map<?, ?>) o.get("execution");
                    LocalDate tradeDate = parseOrderedAt(ExternalValues.text(o.get("orderedAt")));
                    String currency = ExternalValues.text(o.get("currency"));
                    if (currency.isEmpty()) currency = Currency.KRW.value();

                    return BrokerTransaction.builder()
                            .tradeDate(tradeDate)
                            .stockCode(ExternalValues.text(o.get("symbol")))
                            .stockName(ExternalValues.text(o.get("symbol")))
                            .tradeType(ExternalValues.text(o.get("side")))
                            .currency(currency)
                            .quantity(exec != null ? ExternalValues.toLong(exec.get("filledQuantity"))           : 0L)
                            .price(exec != null    ? ExternalValues.toBigDecimal(exec.get("averageFilledPrice")) : BigDecimal.ZERO)
                            .amount(exec != null   ? ExternalValues.toBigDecimal(exec.get("filledAmount"))       : BigDecimal.ZERO)
                            .fee(exec != null      ? ExternalValues.toBigDecimal(exec.get("commission"))         : BigDecimal.ZERO)
                            .build();
                })
                .toList();
    }

    /* ──────────────────────────────────────────────────────────────
       종목 캔들 차트 조회 (공식 Open API)
       GET /api/v1/candles?symbol=&interval=1m|1d&count=(≤200)&before=&adjusted=true
       응답: { result: { candles: [{timestamp, openPrice, highPrice, lowPrice, closePrice, volume, currency}], nextBefore } }
         - 응답은 최신→과거 순. count 200 제한은 nextBefore 커서로 targetCount 까지 페이지네이션
         - 이어붙인 뒤 과거→최신으로 뒤집어 반환 (Yahoo 경로와 동일 정렬)

       @param interval  "1m"(분봉) | "1d"(일봉)
       @param intraday  분봉이면 라벨에 시:분 포함
       @param country   KR | US — 라벨 타임존 결정
       ────────────────────────────────────────────────────────────── */
    @SuppressWarnings("unchecked")
    public List<StockChartResponse.CandleItem> fetchCandles(String appKey, String appSecret,
                                                            String symbol, String interval,
                                                            int targetCount, boolean intraday, String country) {
        String token = fetchAccessToken(appKey, appSecret);
        if (token == null) return Collections.emptyList();

        ZoneId zone = Country.KR.value().equals(country) ? ZoneId.of("Asia/Seoul") : ZoneId.of("America/New_York");
        DateTimeFormatter fmt = DateTimeFormatter
                .ofPattern(intraday ? "yyyy-MM-dd HH:mm" : "yyyy-MM-dd").withZone(zone);

        List<StockChartResponse.CandleItem> acc = new ArrayList<>();
        String before = null;
        int guard = 0;

        while (acc.size() < targetCount && guard++ < 8) {
            final int    want        = Math.min(200, targetCount - acc.size());
            final String beforeParam = before;

            Map<?, ?> response;
            try {
                response = webClient.get()
                        .uri(b -> {
                            b.path("/api/v1/candles")
                             .queryParam("symbol",   symbol)
                             .queryParam("interval", interval)
                             .queryParam("count",    want)
                             .queryParam("adjusted", true);
                            if (beforeParam != null) b.queryParam("before", beforeParam);
                            return b.build();
                        })
                        .header("Authorization", "Bearer " + token)
                        .retrieve()
                        .bodyToMono(Map.class)
                        .block();
            } catch (Exception e) {
                log.warn("[TossInvestClient] 캔들 조회 실패 - {} {}: {}", symbol, interval, e.getMessage());
                break;  /* 부분 수집분은 유지하고 중단 → 상위에서 비면 Yahoo 폴백 */
            }

            if (response == null) break;
            Map<?, ?> result = (Map<?, ?>) response.get("result");
            if (result == null) break;
            List<Map<?, ?>> candles = (List<Map<?, ?>>) result.get("candles");
            if (candles == null || candles.isEmpty()) break;

            for (Map<?, ?> c : candles) {
                String tsRaw = ExternalValues.text(c.get("timestamp"));
                Instant inst = parseTossInstant(tsRaw);
                String  date = inst != null ? fmt.format(inst)
                        : (tsRaw.length() >= 10 ? tsRaw.substring(0, 10) : tsRaw);
                acc.add(StockChartResponse.CandleItem.builder()
                        .date(date)
                        .open(toDouble(c.get("openPrice")))
                        .high(toDouble(c.get("highPrice")))
                        .low(toDouble(c.get("lowPrice")))
                        .close(toDouble(c.get("closePrice")))
                        .volume((long) toDouble(c.get("volume")))
                        .extended(false)
                        .build());
            }

            Object nb = result.get("nextBefore");
            before = (nb == null) ? null : nb.toString();
            if (before == null) break;
        }

        Collections.reverse(acc);  /* 최신→과거 누적 → 과거→최신 */
        log.info("[TossInvestClient] 캔들 조회 완료 - {} {} {}건", symbol, interval, acc.size());
        return acc;
    }

    static Instant parseTossInstant(String s) {
        if (s == null || s.isBlank()) return null;
        /* 토스 응답의 시각 형식이 API마다 달라 오프셋 포함 → UTC(Z) → 오프셋 없는 KST 순으로 시도한다. 형식이 안 맞는 실패는 다음 형식으로 넘어가는 정상 흐름 */
        try {
            return OffsetDateTime.parse(s).toInstant();
        } catch (DateTimeParseException e) {
            log.trace("[TossInvestClient] 오프셋 시각 형식 아님: {}", s);
        }
        try {
            return Instant.parse(s);
        } catch (DateTimeParseException e) {
            log.trace("[TossInvestClient] UTC 시각 형식 아님: {}", s);
        }
        try {
            return LocalDateTime.parse(s.substring(0, Math.min(19, s.length())))
                    .atZone(ZoneId.of("Asia/Seoul")).toInstant();
        } catch (DateTimeParseException e) {
            log.debug("[TossInvestClient] 시각 해석 실패, null 처리: {}", s);
        }
        return null;
    }

    private double toDouble(Object val) {
        if (val == null || val.toString().isBlank()) return 0.0;
        try { return Double.parseDouble(val.toString()); } catch (Exception e) { return 0.0; }
    }

    /* ── 헬퍼 ───────────────────────────────────────────────────── */

    /* Price 스키마의 .krw 필드 추출 */
    @SuppressWarnings("unchecked")
    private BigDecimal nestedKrw(Map<?, ?> parent, String key) {
        Object child = parent.get(key);
        if (child instanceof Map) return ExternalValues.toBigDecimal(((Map<?, ?>) child).get("krw"));
        return ExternalValues.toBigDecimal(child);
    }

    /* Price 스키마의 .usd 필드 추출 (null → 0) */
    @SuppressWarnings("unchecked")
    private BigDecimal nestedUsd(Map<?, ?> parent, String key) {
        Object child = parent.get(key);
        if (child instanceof Map) {
            Object usd = ((Map<?, ?>) child).get("usd");
            return usd == null ? BigDecimal.ZERO : ExternalValues.toBigDecimal(usd);
        }
        return BigDecimal.ZERO;
    }

    /* USD → KRW 환산 (소수점 이하 반올림) */
    private BigDecimal toKrw(BigDecimal usdAmt, BigDecimal rate) {
        if (usdAmt == null || usdAmt.compareTo(BigDecimal.ZERO) == 0) return BigDecimal.ZERO;
        return usdAmt.multiply(rate).setScale(0, RoundingMode.HALF_UP);
    }

    private LocalDate parseOrderedAt(String orderedAt) {
        if (orderedAt == null || orderedAt.isBlank()) return LocalDate.now();
        try {
            return LocalDateTime.parse(
                    orderedAt.substring(0, 19),
                    DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss")
            ).toLocalDate();
        } catch (Exception e) {
            return LocalDate.now();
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
