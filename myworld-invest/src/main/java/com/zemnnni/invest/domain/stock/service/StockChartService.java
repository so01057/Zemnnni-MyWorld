/**
 * @작성자 : jaemin.shin
 * @파일명 : StockChartService
 * @작성일 : 2026-06-19
 * @설명 : 종목 일봉 차트 조회 서비스 — Yahoo Finance v8 API 사용 (API 키 불필요)
 *         국내: {code}.KS (KOSPI) 또는 {code}.KQ (KOSDAQ) 자동 판별
 *         해외: 코드 그대로 조회
 */
package com.zemnnni.invest.domain.stock.service;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import com.zemnnni.invest.domain.broker.service.BrokerKeyService;
import com.zemnnni.invest.domain.stock.dto.StockChartResponse;
import com.zemnnni.invest.domain.stock.entity.StockMaster;
import com.zemnnni.invest.domain.stock.repository.StockMasterRepository;
import com.zemnnni.invest.domain.stock.support.StockCodes;
import com.zemnnni.invest.global.constants.BrokerCode;
import com.zemnnni.invest.global.integration.toss.TossInvestClient;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.reactive.function.client.WebClient;

import java.time.DateTimeException;
import java.time.Instant;
import java.time.LocalTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.List;

@Slf4j
public class StockChartService {

    private final StockMasterRepository    stockMasterRepository;
    private final ObjectMapper      objectMapper;
    private final BrokerKeyService  brokerKeyService;
    private final TossInvestClient  tossInvestClient;

    private static final String YAHOO_URL  = "https://query1.finance.yahoo.com";
    private static final String MOZILLA_UA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36";
    private static final ZoneId DEFAULT_ZONE = ZoneId.of("Asia/Seoul");

    public StockChartService(StockMasterRepository stockMasterRepository, ObjectMapper objectMapper,
                             BrokerKeyService brokerKeyService, TossInvestClient tossInvestClient) {
        this.stockMasterRepository = stockMasterRepository;
        this.objectMapper          = objectMapper;
        this.brokerKeyService      = brokerKeyService;
        this.tossInvestClient      = tossInvestClient;
    }

    /* period: 1D | 1W | 1M | 3M | 6M | 1Y  (1D·1W 는 인트라데이) */
    public StockChartResponse getChart(String userId, String stockCode, String period) {
        StockMaster master = stockMasterRepository.findById(stockCode).orElse(null);

        String country = master != null ? master.getCountry() : StockCodes.countryOf(stockCode);
        String name    = master != null ? (master.getNameKr() != null ? master.getNameKr() : master.getNameEn()) : stockCode;
        String currency = "KR".equals(country) ? "KRW" : "USD";

        /* 1순위: 유저의 토스 공식 API (등록된 키). 1W(15분봉)는 토스 미지원이라 Yahoo 사용 */
        if (userId != null && !"1W".equals(period)) {
            UserBrokerKey toss = findTossKey(userId);
            if (toss != null) {
                StockChartResponse tossChart = fetchFromToss(toss, stockCode, period, country, name, currency);
                if (tossChart != null && tossChart.getCandles() != null && !tossChart.getCandles().isEmpty()) {
                    return tossChart;
                }
                log.info("[StockChartService] 토스 캔들 비어있음 → Yahoo 폴백 - {} {}", stockCode, period);
            }
        }

        return fetchFromYahoo(stockCode, period, country, name, currency);
    }

    /* ── 토스 공식 캔들 (interval 1m·1d, count 페이지네이션) ── */
    private StockChartResponse fetchFromToss(UserBrokerKey toss, String stockCode, String period,
                                             String country, String name, String currency) {
        boolean intraday = "1D".equals(period);
        String  interval = intraday ? "1m" : "1d";
        int     count    = switch (period) {
            case "1D" -> 400;   /* 당일 분봉 (페이지네이션으로 풀 세션) */
            case "1M" -> 25;
            case "3M" -> 70;
            case "6M" -> 140;
            case "1Y" -> 260;
            default   -> 25;
        };

        List<StockChartResponse.CandleItem> candles =
                tossInvestClient.fetchCandles(toss.getAppKey(), toss.getAppSecret(),
                        stockCode, interval, count, intraday, country);

        if (candles.isEmpty()) return null;

        log.info("[StockChartService] 토스 공식 캔들 사용 - {} {} {}건", stockCode, period, candles.size());
        return StockChartResponse.builder()
                .stockCode(stockCode)
                .stockName(name)
                .currency(currency)
                .candles(candles)
                .build();
    }

    private UserBrokerKey findTossKey(String userId) {
        try {
            return brokerKeyService.getDecryptedKeys(userId).stream()
                    .filter(k -> BrokerCode.TOSS.value().equals(k.getBrokerCode()))
                    .findFirst().orElse(null);
        } catch (Exception e) {
            log.warn("[StockChartService] 토스 키 조회 실패 - userId: {}: {}", userId, e.getMessage());
            return null;
        }
    }

    /* ── Yahoo Finance v8 (무인증 폴백, 인트라데이·시간외 지원) ── */
    private StockChartResponse fetchFromYahoo(String stockCode, String period,
                                              String country, String name, String currency) {
        String yahooInterval;
        String yahooRange;
        boolean intraday;
        switch (period) {
            case "1D" -> { yahooInterval = "1m";  yahooRange = "1d";  intraday = true;  }
            case "1W" -> { yahooInterval = "15m"; yahooRange = "5d";  intraday = true;  }
            case "3M" -> { yahooInterval = "1d";  yahooRange = "3mo"; intraday = false; }
            case "6M" -> { yahooInterval = "1d";  yahooRange = "6mo"; intraday = false; }
            case "1Y" -> { yahooInterval = "1d";  yahooRange = "1y";  intraday = false; }
            default   -> { yahooInterval = "1d";  yahooRange = "1mo"; intraday = false; }
        }

        log.info("[StockChartService] 차트 조회 - stockCode: {}, period: {}, country: {}", stockCode, period, country);

        String yahooSymbol;
        JsonNode result;

        if ("KR".equals(country)) {
            yahooSymbol = stockCode + ".KS";
            result = fetchYahooChart(yahooSymbol, yahooInterval, yahooRange, intraday);
            if (result == null) {
                yahooSymbol = stockCode + ".KQ";
                result = fetchYahooChart(yahooSymbol, yahooInterval, yahooRange, intraday);
            }
        } else {
            yahooSymbol = stockCode;
            result = fetchYahooChart(yahooSymbol, yahooInterval, yahooRange, intraday);
        }

        if (result == null) {
            log.warn("[StockChartService] Yahoo Finance 차트 조회 실패 - symbol: {}", yahooSymbol);
            return StockChartResponse.builder()
                    .stockCode(stockCode)
                    .stockName(name)
                    .currency(currency)
                    .candles(List.of())
                    .build();
        }

        JsonNode meta = result.path("meta");
        if (name == null || name.equals(stockCode)) {
            String yName = meta.path("longName").asText(null);
            if (yName == null) yName = meta.path("shortName").asText(null);
            if (yName != null) name = yName;
        }
        currency = meta.path("currency").asText(currency);

        /* 인트라데이는 거래소 현지 시간(HH:mm), 일봉은 날짜(yyyy-MM-dd)로 라벨링 */
        ZoneId zone = resolveZone(meta);
        DateTimeFormatter fmt = intraday
                ? DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm").withZone(zone)
                : DateTimeFormatter.ofPattern("yyyy-MM-dd").withZone(zone);

        /* 정규장 시간대 (거래소 현지) — 이 밖이면 시간외로 표시 */
        LocalTime regOpen  = "KR".equals(country) ? LocalTime.of(9, 0)  : LocalTime.of(9, 30);
        LocalTime regClose = "KR".equals(country) ? LocalTime.of(15, 30) : LocalTime.of(16, 0);

        List<Long> timestamps = new ArrayList<>();
        result.path("timestamp").forEach(n -> timestamps.add(n.asLong()));

        JsonNode quote  = result.path("indicators").path("quote").get(0);
        JsonNode opens  = quote.path("open");
        JsonNode highs  = quote.path("high");
        JsonNode lows   = quote.path("low");
        JsonNode closes = quote.path("close");
        JsonNode vols   = quote.path("volume");

        List<StockChartResponse.CandleItem> candles = new ArrayList<>();
        for (int i = 0; i < timestamps.size(); i++) {
            JsonNode c = closes.get(i);
            if (c == null || c.isNull()) continue;  /* 거래 없는 구간 스킵 */

            Instant ts   = Instant.ofEpochSecond(timestamps.get(i));
            String  date = fmt.format(ts);

            boolean extended = false;
            if (intraday) {
                LocalTime lt = ts.atZone(zone).toLocalTime();
                extended = lt.isBefore(regOpen) || !lt.isBefore(regClose);
            }

            candles.add(StockChartResponse.CandleItem.builder()
                    .date(date)
                    .open(safeDouble(opens.get(i)))
                    .high(safeDouble(highs.get(i)))
                    .low(safeDouble(lows.get(i)))
                    .close(safeDouble(c))
                    .volume(safeVol(vols.get(i)))
                    .extended(extended)
                    .build());
        }

        return StockChartResponse.builder()
                .stockCode(stockCode)
                .stockName(name)
                .currency(currency)
                .candles(candles)
                .build();
    }

    private JsonNode fetchYahooChart(String symbol, String interval, String range, boolean includePrePost) {
        try {
            String body = WebClient.create(YAHOO_URL)
                    .get()
                    .uri("/v8/finance/chart/" + symbol + "?interval=" + interval + "&range=" + range
                            + (includePrePost ? "&includePrePost=true" : ""))
                    .header("User-Agent", MOZILLA_UA)
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            if (body == null) return null;
            JsonNode root   = objectMapper.readTree(body);
            JsonNode result = root.path("chart").path("result");
            if (result.isArray() && !result.isEmpty()) {
                return result.get(0);
            }
        } catch (Exception e) {
            log.debug("[StockChartService] Yahoo Finance 호출 실패 - symbol: {}, error: {}", symbol, e.getMessage());
        }
        return null;
    }

    /* Yahoo meta 의 거래소 타임존 → 인트라데이 라벨 기준 (없으면 Asia/Seoul) */
    private ZoneId resolveZone(JsonNode meta) {
        try {
            String tz = meta.path("exchangeTimezoneName").asText(null);
            if (tz != null && !tz.isBlank()) return ZoneId.of(tz);
        } catch (DateTimeException e) {
            /* Yahoo가 알 수 없는 타임존 이름을 주면 기본 시간대로 대체한다 */
            log.debug("[StockChartService] 거래소 타임존 해석 실패, 기본 시간대 사용: {}", e.getMessage());
        }
        return DEFAULT_ZONE;
    }

    private double safeDouble(JsonNode n) {
        return n == null || n.isNull() ? 0.0 : n.asDouble(0.0);
    }

    private long safeVol(JsonNode n) {
        return n == null || n.isNull() ? 0L : n.asLong(0L);
    }
}
