/**
 * @작성자 : jaemin.shin
 * @파일명 : StockDetailService
 * @작성일 : 2026-06-19
 * @설명 : 종목 상세 정보 서비스
 *         국내(KR): Naver 실시간 API (현재가·EPS·BPS·배당) + Yahoo Finance (52주 고저)
 *         해외(US): Yahoo Finance (현재가·52주 고저·거래량)
 */
package com.zemnnni.invest.domain.stock.service;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.invest.domain.stock.dto.StockDetailResponse;
import com.zemnnni.invest.domain.stock.dto.StockQuote;
import com.zemnnni.invest.domain.stock.entity.StockMaster;
import com.zemnnni.invest.domain.stock.repository.StockMasterRepository;
import com.zemnnni.invest.domain.stock.support.StockCodes;
import com.zemnnni.invest.global.constants.StockType;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.reactive.function.client.WebClient;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.DayOfWeek;
import java.time.LocalTime;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.util.Objects;

@Slf4j
public class StockDetailService {

    private final StockMasterRepository stockMasterRepository;
    private final ObjectMapper   objectMapper;

    private static final String NAVER_POLLING_URL = "https://polling.finance.naver.com";
    private static final String YAHOO_URL         = "https://query1.finance.yahoo.com";
    private static final String MOZILLA_UA        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36";

    public StockDetailService(StockMasterRepository stockMasterRepository, ObjectMapper objectMapper) {
        this.stockMasterRepository = stockMasterRepository;
        this.objectMapper          = objectMapper;
    }

    /* 실시간 폴링용 경량 현재가 — KR: Naver 실시간, US: Yahoo meta */
    public StockQuote getQuote(String stockCode) {
        StockMaster master  = stockMasterRepository.findById(stockCode).orElse(null);
        String      country = master != null ? master.getCountry() : StockCodes.countryOf(stockCode);
        String      market  = master != null ? master.getMarket()  : null;

        BigDecimal current;
        BigDecimal prevClose;
        BigDecimal high;
        BigDecimal low;
        String     currency;
        String     marketState;

        if ("KR".equals(country)) {
            JsonNode naver = fetchNaver(stockCode);
            current      = bd(naver, "nv");
            prevClose    = bd(naver, "sv");
            high         = bd(naver, "hv");
            low          = bd(naver, "lv");
            currency     = "KRW";
            marketState  = krMarketState();
        } else {
            JsonNode yahoo = fetchYahooMeta(stockCode);
            current      = bdYahoo(yahoo, "regularMarketPrice");
            prevClose    = bdYahoo(yahoo, "chartPreviousClose");
            high         = bdYahoo(yahoo, "regularMarketDayHigh");
            low          = bdYahoo(yahoo, "regularMarketDayLow");
            currency     = yahoo != null ? yahoo.path("currency").asText("USD") : "USD";
            marketState  = yahoo != null ? yahoo.path("marketState").asText(null) : null;
        }

        BigDecimal change     = current != null && prevClose != null ? current.subtract(prevClose) : null;
        BigDecimal changeRate = change != null && prevClose != null && prevClose.compareTo(BigDecimal.ZERO) != 0
                ? change.divide(prevClose, 6, RoundingMode.HALF_UP).multiply(BigDecimal.valueOf(100)) : null;

        return StockQuote.builder()
                .stockCode(stockCode)
                .currency(currency)
                .currentPrice(current)
                .prevClosePrice(prevClose)
                .priceChange(change)
                .priceChangeRate(changeRate)
                .highPrice(high)
                .lowPrice(low)
                .marketState(marketState)
                .asOf(System.currentTimeMillis())
                .build();
    }

    /* 국내 장 상태 추정 (KST 평일 09:00~15:30 = REGULAR) */
    private String krMarketState() {
        ZonedDateTime now = ZonedDateTime.now(ZoneId.of("Asia/Seoul"));
        DayOfWeek dow = now.getDayOfWeek();
        if (dow == DayOfWeek.SATURDAY || dow == DayOfWeek.SUNDAY) return "CLOSED";
        LocalTime t = now.toLocalTime();
        if (t.isBefore(LocalTime.of(9, 0)))   return "PRE";
        if (t.isAfter(LocalTime.of(15, 30)))  return "POST";
        return "REGULAR";
    }

    public StockDetailResponse getDetail(String stockCode) {
        StockMaster master = stockMasterRepository.findById(stockCode).orElse(null);

        String country   = master != null ? master.getCountry() : StockCodes.countryOf(stockCode);
        String market    = master != null ? master.getMarket()  : null;
        String stockType = master != null && master.getStockType() != null ? master.getStockType() : StockType.STOCK.value();
        String name      = master != null ? (master.getNameKr() != null ? master.getNameKr() : master.getNameEn()) : stockCode;

        if ("KR".equals(country)) {
            StockDetailResponse response = buildDomestic(stockCode, name, market, stockType);
            /* Naver nav 신호로 확정된 ETF 여부를 마스터에 자가 반영 (다음 검색/조회부터 정확한 값 노출) */
            if (master != null && !Objects.equals(master.getStockType(), response.getStockType())) {
                master.setStockType(response.getStockType());
                stockMasterRepository.save(master);
            }
            return response;
        } else {
            return buildOverseas(stockCode, name, market, country, stockType);
        }
    }

    /* 국내: Naver 실시간 + Yahoo 52주 */
    private StockDetailResponse buildDomestic(String stockCode, String stockName, String market, String stockType) {
        JsonNode naver = fetchNaver(stockCode);

        BigDecimal currentPrice = bd(naver, "nv");
        BigDecimal prevClose    = bd(naver, "sv");
        BigDecimal open         = bd(naver, "ov");
        BigDecimal high         = bd(naver, "hv");
        BigDecimal low          = bd(naver, "lv");
        BigDecimal eps          = bd(naver, "eps");
        BigDecimal bps          = bd(naver, "bps");
        BigDecimal divPerShare  = bd(naver, "dv");
        long       volume       = lng(naver, "aq");
        BigDecimal tradingAmt   = bdd(naver, "aa");
        long       shares       = lng(naver, "countOfListedStock");

        /* Naver 응답의 nav(순자산가치)는 ETF에만 존재 — 마스터 분류보다 우선하는 확정 신호 */
        String resolvedStockType = naver != null && naver.hasNonNull("nav")
                ? StockType.ETF.value() : stockType;

        BigDecimal change     = currentPrice != null && prevClose != null
                ? currentPrice.subtract(prevClose) : null;
        BigDecimal changeRate = change != null && prevClose != null && prevClose.compareTo(BigDecimal.ZERO) != 0
                ? change.divide(prevClose, 6, RoundingMode.HALF_UP).multiply(BigDecimal.valueOf(100)) : null;
        BigDecimal per        = computeRatio(currentPrice, eps);
        BigDecimal pbr        = computeRatio(currentPrice, bps);
        BigDecimal divYield   = divPerShare != null && currentPrice != null && currentPrice.compareTo(BigDecimal.ZERO) != 0
                ? divPerShare.divide(currentPrice, 6, RoundingMode.HALF_UP).multiply(BigDecimal.valueOf(100)) : null;
        BigDecimal marketCap  = currentPrice != null && shares > 0
                ? currentPrice.multiply(BigDecimal.valueOf(shares)) : null;

        /* 52주 고저 */
        String suffix = "KOSDAQ".equals(market) ? ".KQ" : ".KS";
        JsonNode yahoo = fetchYahooMeta(stockCode + suffix);
        BigDecimal wk52High = bdYahoo(yahoo, "fiftyTwoWeekHigh");
        BigDecimal wk52Low  = bdYahoo(yahoo, "fiftyTwoWeekLow");
        if (stockName == null || stockName.equals(stockCode)) {
            String yName = yahoo != null ? yahoo.path("longName").asText(null) : null;
            if (yName != null) stockName = yName;
        }

        String resolvedMarket = market;
        if (resolvedMarket == null) {
            String exchange = yahoo != null ? yahoo.path("fullExchangeName").asText(null) : null;
            if ("KSC".equals(exchange) || "KSE".equals(exchange)) resolvedMarket = "KOSPI";
            else if ("KOE".equals(exchange))                       resolvedMarket = "KOSDAQ";
        }

        return StockDetailResponse.builder()
                .stockCode(stockCode)
                .stockName(stockName)
                .market(resolvedMarket)
                .country("KR")
                .stockType(resolvedStockType)
                .currency("KRW")
                .currentPrice(currentPrice)
                .prevClosePrice(prevClose)
                .priceChange(change)
                .priceChangeRate(changeRate)
                .openPrice(open)
                .highPrice(high)
                .lowPrice(low)
                .weekHigh52(wk52High)
                .weekLow52(wk52Low)
                .volume(volume > 0 ? volume : null)
                .tradingAmount(tradingAmt)
                .eps(eps)
                .bps(bps)
                .per(per)
                .pbr(pbr)
                .dividendPerShare(divPerShare)
                .dividendYield(divYield)
                .sharesOutstanding(shares > 0 ? shares : null)
                .marketCap(marketCap)
                .build();
    }

    /* 해외: Yahoo Finance만 사용 */
    private StockDetailResponse buildOverseas(String stockCode, String stockName, String market, String country, String stockType) {
        JsonNode yahoo = fetchYahooMeta(stockCode);

        BigDecimal currentPrice = bdYahoo(yahoo, "regularMarketPrice");
        BigDecimal prevClose    = bdYahoo(yahoo, "chartPreviousClose");
        BigDecimal open         = bdYahoo(yahoo, "regularMarketOpen");
        BigDecimal high         = bdYahoo(yahoo, "regularMarketDayHigh");
        BigDecimal low          = bdYahoo(yahoo, "regularMarketDayLow");
        BigDecimal wk52High     = bdYahoo(yahoo, "fiftyTwoWeekHigh");
        BigDecimal wk52Low      = bdYahoo(yahoo, "fiftyTwoWeekLow");
        long       volume       = yahoo != null ? yahoo.path("regularMarketVolume").asLong(0) : 0;

        BigDecimal change     = currentPrice != null && prevClose != null
                ? currentPrice.subtract(prevClose) : null;
        BigDecimal changeRate = change != null && prevClose != null && prevClose.compareTo(BigDecimal.ZERO) != 0
                ? change.divide(prevClose, 6, RoundingMode.HALF_UP).multiply(BigDecimal.valueOf(100)) : null;

        if ((stockName == null || stockName.equals(stockCode)) && yahoo != null) {
            String yName = yahoo.path("longName").asText(null);
            if (yName != null) stockName = yName;
        }

        String resolvedMarket = market;
        if (resolvedMarket == null && yahoo != null) {
            String exc = yahoo.path("fullExchangeName").asText(null);
            if (exc != null) resolvedMarket = exc;
        }

        String currency = yahoo != null ? yahoo.path("currency").asText("USD") : "USD";

        return StockDetailResponse.builder()
                .stockCode(stockCode)
                .stockName(stockName)
                .market(resolvedMarket)
                .country(country != null ? country : "US")
                .stockType(stockType)
                .currency(currency)
                .currentPrice(currentPrice)
                .prevClosePrice(prevClose)
                .priceChange(change)
                .priceChangeRate(changeRate)
                .openPrice(open)
                .highPrice(high)
                .lowPrice(low)
                .weekHigh52(wk52High)
                .weekLow52(wk52Low)
                .volume(volume > 0 ? volume : null)
                .build();
    }

    /* Naver 실시간 시세 API */
    private JsonNode fetchNaver(String stockCode) {
        try {
            String body = WebClient.create(NAVER_POLLING_URL)
                    .get()
                    .uri("/api/realtime?query=SERVICE_ITEM:" + stockCode)
                    .header("User-Agent", MOZILLA_UA)
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            if (body == null) return null;
            JsonNode root  = objectMapper.readTree(body);
            JsonNode datas = root.path("result").path("areas").get(0).path("datas");
            if (datas != null && datas.isArray() && !datas.isEmpty()) {
                return datas.get(0);
            }
        } catch (Exception e) {
            log.warn("[StockDetailService] Naver API 호출 실패 - stockCode: {}, error: {}", stockCode, e.getMessage());
        }
        return null;
    }

    /* Yahoo Finance v8 chart meta */
    private JsonNode fetchYahooMeta(String symbol) {
        /* .KS 실패 시 .KQ 재시도 (국내 KOSDAQ 종목 대응) */
        JsonNode meta = fetchYahooMetaOnce(symbol);
        if (meta == null && symbol.endsWith(".KS")) {
            meta = fetchYahooMetaOnce(symbol.replace(".KS", ".KQ"));
        }
        return meta;
    }

    private JsonNode fetchYahooMetaOnce(String symbol) {
        try {
            String body = WebClient.create(YAHOO_URL)
                    .get()
                    .uri("/v8/finance/chart/" + symbol + "?interval=1d&range=5d")
                    .header("User-Agent", MOZILLA_UA)
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            if (body == null) return null;
            JsonNode root   = objectMapper.readTree(body);
            JsonNode result = root.path("chart").path("result");
            if (result.isArray() && !result.isEmpty()) {
                return result.get(0).path("meta");
            }
        } catch (Exception e) {
            log.debug("[StockDetailService] Yahoo Finance 호출 실패 - symbol: {}, error: {}", symbol, e.getMessage());
        }
        return null;
    }

    private BigDecimal bd(JsonNode node, String field) {
        if (node == null) return null;
        JsonNode v = node.get(field);
        if (v == null || v.isNull()) return null;
        try { return new BigDecimal(v.asText()); } catch (Exception e) { return null; }
    }

    private BigDecimal bdd(JsonNode node, String field) {
        if (node == null) return null;
        JsonNode v = node.get(field);
        if (v == null || v.isNull()) return null;
        double d = v.asDouble(Double.NaN);
        if (Double.isNaN(d)) return null;
        return BigDecimal.valueOf(d).setScale(0, RoundingMode.HALF_UP);
    }

    private long lng(JsonNode node, String field) {
        if (node == null) return 0;
        JsonNode v = node.get(field);
        return v == null || v.isNull() ? 0 : v.asLong(0);
    }

    private BigDecimal bdYahoo(JsonNode node, String field) {
        if (node == null) return null;
        JsonNode v = node.get(field);
        if (v == null || v.isNull() || !v.isNumber()) return null;
        return BigDecimal.valueOf(v.asDouble());
    }

    private BigDecimal computeRatio(BigDecimal price, BigDecimal divisor) {
        if (price == null || divisor == null || divisor.compareTo(BigDecimal.ZERO) == 0) return null;
        try { return price.divide(divisor, 2, RoundingMode.HALF_UP); } catch (Exception e) { return null; }
    }
}
