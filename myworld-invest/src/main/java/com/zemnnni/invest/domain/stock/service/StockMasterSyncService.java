/**
 * @작성자 : jaemin.shin
 * @파일명 : StockMasterSyncService
 * @작성일 : 2026-06-16
 * @설명 : 종목 마스터 동기화 서비스
 *
 *   검색      : DB 부분 일치 (종목코드 정확 일치 → 코드 앞부분 일치 → 국내 우선)
 *   국내 데이터 : KRX data.krx.co.kr MDCSTAT01901 (KOSPI + KOSDAQ 전종목)
 *   해외 데이터 : Nasdaq FTP nasdaqlisted.txt / otherlisted.txt (NASDAQ + NYSE + AMEX 전종목)
 *   DB 저장   : JdbcTemplate 배치 upsert (ON CONFLICT DO UPDATE) — 기존 한글명 보존
 *   동기화 주기 : 매주 월요일 새벽 1시 (@Scheduled)
 */
package com.zemnnni.invest.domain.stock.service;

import com.zemnnni.invest.domain.stock.dto.StockSearchResult;
import com.zemnnni.invest.domain.stock.entity.StockMaster;
import com.zemnnni.invest.domain.stock.repository.StockMasterRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.jdbc.core.JdbcTemplate;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.invest.global.constants.Country;
import com.zemnnni.invest.global.constants.Market;
import com.zemnnni.invest.global.constants.StockType;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.web.reactive.function.client.WebClient;

import java.sql.Timestamp;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

@Slf4j
public class StockMasterSyncService {

    private static final String KIND_URL   = "https://kind.krx.co.kr";
    private static final String NASDAQ_URL = "https://www.nasdaqtrader.com";

    /* KIND 상장법인목록엔 ETF 여부 컬럼이 없어, 국내 자산운용사 ETF 브랜드 접두어로 이름을 보고 판별 */
    private static final String[] KR_ETF_BRAND_PREFIXES = {
            "KODEX", "TIGER", "KBSTAR", "ARIRANG", "HANARO", "ACE", "SOL",
            "KOSEF", "KINDEX", "TIMEFOLIO"
    };
    /* 일반 단어인 한글 브랜드는 접두어만 보면 "파워로직스" 같은 일반 종목이 걸리므로, ETF 이름 형식(브랜드 + 공백 + 상품명)일 때만 인정 */
    private static final String[] KR_ETF_WORD_BRANDS = { "마이티", "파워", "히어로즈" };

    private static final String UPSERT_SQL = """
            INSERT INTO inv_stock_master
                (stock_code, name_kr, name_en, market, country, stock_type, use_yn, sync_dt)
            VALUES (?, ?, ?, ?, ?, ?, 'Y', ?)
            ON CONFLICT (stock_code) DO UPDATE SET
                name_en    = CASE WHEN EXCLUDED.name_en <> '' THEN EXCLUDED.name_en
                                  ELSE inv_stock_master.name_en END,
                name_kr    = CASE WHEN EXCLUDED.name_kr <> '' THEN EXCLUDED.name_kr
                                  ELSE inv_stock_master.name_kr END,
                market     = EXCLUDED.market,
                country    = EXCLUDED.country,
                stock_type = EXCLUDED.stock_type,
                use_yn     = 'Y',
                sync_dt    = EXCLUDED.sync_dt
            """;

    private final StockMasterRepository stockMasterRepository;
    private final JdbcTemplate   jdbcTemplate;
    private final WebClient      kindWebClient;
    private final WebClient      nasdaqWebClient;

    public StockMasterSyncService(StockMasterRepository stockMasterRepository,
                                  JdbcTemplate jdbcTemplate) {
        this.stockMasterRepository = stockMasterRepository;
        this.jdbcTemplate          = jdbcTemplate;
        this.kindWebClient         = WebClient.builder()
                .baseUrl(KIND_URL)
                .defaultHeader("User-Agent", "Mozilla/5.0")
                .codecs(c -> c.defaultCodecs().maxInMemorySize(5 * 1024 * 1024))
                .build();
        this.nasdaqWebClient = WebClient.builder()
                .baseUrl(NASDAQ_URL)
                .codecs(c -> c.defaultCodecs().maxInMemorySize(10 * 1024 * 1024))
                .build();
    }

    /* ── 종목명/코드 통합 검색 ──
       순위는 StockMasterRepository.search 가 정한다: 종목코드 정확 일치 → 코드 앞부분 일치 → 국내 우선 → 이름순.
       ────────────────────────────────────────────────────────────── */
    public List<StockSearchResult> search(String query) {
        if (query == null || query.isBlank()) return List.of();
        return stockMasterRepository.search(query.trim()).stream().map(StockSearchResult::from).toList();
    }

    /* ── Pod 기동 시 초기화 ── */
    public void initOnStartup() {
        try {
            long total    = stockMasterRepository.count();
            long domestic = stockMasterRepository.countByCountry(Country.KR.value());

            if (total == 0) {
                log.info("[StockMasterSyncService] DB 비어있음 — 전체 동기화 시작");
                syncAll();
            } else if (domestic == 0) {
                log.info("[StockMasterSyncService] 국내 종목 없음 — KIND 동기화");
                syncKindMarket();
            } else {
                log.info("[StockMasterSyncService] DB 존재 ({}건, 국내 {}건) — 동기화 건너뜀", total, domestic);
            }
        } catch (Exception e) {
            log.error("[StockMasterSyncService] 초기화 실패: {}", e.getMessage());
        }
    }

    /* ── 전체 동기화 (KRX + Nasdaq → DB) ── */
    @Scheduled(cron = "0 0 1 ? * MON")
    public void syncAll() {
        log.info("[StockMasterSyncService] 종목 마스터 전체 동기화 시작");
        int domestic = syncKindMarket();
        int nasdaq   = syncNasdaqFtp("/dynamic/SymDir/nasdaqlisted.txt", true);
        int others   = syncNasdaqFtp("/dynamic/SymDir/otherlisted.txt",  false);
        log.info("[StockMasterSyncService] 동기화 완료 — 국내: {}건, NASDAQ: {}건, NYSE/AMEX: {}건",
                domestic, nasdaq, others);
    }

    /* ──────────────────────────────────────────────────────────────
       KIND 국내 상장 종목 동기화
       GET kind.krx.co.kr/corpgeneral/corpList.do?method=download&searchType=13
       응답: EUC-KR HTML 테이블 (컬럼: 회사명, 시장구분, 종목코드, ...)
       data.krx.co.kr는 브라우저 세션 필요 → KIND는 세션 불필요
       ────────────────────────────────────────────────────────────── */
    private int syncKindMarket() {
        try {
            byte[] bytes = kindWebClient.get()
                    .uri("/corpgeneral/corpList.do?method=download&searchType=13")
                    .retrieve()
                    .bodyToMono(byte[].class)
                    .block();

            if (bytes == null || bytes.length == 0) return 0;

            String html = new String(bytes, java.nio.charset.Charset.forName("EUC-KR"));

            java.util.regex.Pattern trPat = java.util.regex.Pattern.compile(
                    "<tr[^>]*>(.*?)</tr>", java.util.regex.Pattern.DOTALL | java.util.regex.Pattern.CASE_INSENSITIVE);
            java.util.regex.Pattern tdPat = java.util.regex.Pattern.compile(
                    "<td[^>]*>(.*?)</td>", java.util.regex.Pattern.DOTALL | java.util.regex.Pattern.CASE_INSENSITIVE);
            java.util.regex.Pattern tagPat = java.util.regex.Pattern.compile("<[^>]+>");

            java.util.regex.Matcher trMatcher = trPat.matcher(html);
            Timestamp     now   = Timestamp.valueOf(LocalDateTime.now());
            List<Object[]> batch = new ArrayList<>();
            boolean firstRow = true;

            while (trMatcher.find()) {
                if (firstRow) { firstRow = false; continue; }

                java.util.regex.Matcher tdMatcher = tdPat.matcher(trMatcher.group(1));
                List<String> cells = new ArrayList<>();
                while (tdMatcher.find()) {
                    cells.add(tagPat.matcher(tdMatcher.group(1)).replaceAll("").trim());
                }
                if (cells.size() < 3) continue;

                String name   = cells.get(0);
                String mktStr = cells.get(1);
                String code   = cells.get(2);

                if (!code.matches("\\d{6}") || name.isBlank()) continue;

                String market = mktStr.contains("코스닥") ? Market.KOSDAQ.value() : Market.KOSPI.value();
                /* KIND 상장법인목록엔 ETF 여부 컬럼이 없어 국내 ETF 브랜드 접두어로 판별 */
                String stockType = isKrEtfName(name) ? StockType.ETF.value() : StockType.STOCK.value();
                batch.add(new Object[]{ code, cap(name, 100), "", market, Country.KR.value(),
                        stockType, now });
            }

            if (!batch.isEmpty()) batchUpsert(batch);
            log.info("[StockMasterSyncService] KIND 국내 종목 동기화: {}건", batch.size());
            return batch.size();

        } catch (Exception e) {
            log.error("[StockMasterSyncService] KIND 동기화 실패: {}", e.getMessage());
            return 0;
        }
    }

    /* ──────────────────────────────────────────────────────────────
       Nasdaq FTP 파이프 구분 파일 파싱
       nasdaqlisted.txt  : Symbol|Security Name|Market Category|Test Issue|...|ETF|...
       otherlisted.txt   : ACT Symbol|Security Name|Exchange|CQS Symbol|ETF|Round Lot Size|Test Issue|...
       ────────────────────────────────────────────────────────────── */
    private int syncNasdaqFtp(String path, boolean isNasdaqFile) {
        try {
            String body = nasdaqWebClient.get()
                    .uri(path)
                    .retrieve()
                    .bodyToMono(String.class)
                    .block();

            if (body == null || body.isBlank()) return 0;

            String[]      lines = body.split("\n");
            Timestamp     now   = Timestamp.valueOf(LocalDateTime.now());
            List<Object[]> batch = new ArrayList<>();

            for (int i = 1; i < lines.length; i++) {
                String line = lines[i].trim();
                if (line.isEmpty() || line.startsWith("File Creation")) continue;

                String[] cols = line.split("\\|", -1);
                if (cols.length < 6) continue;

                String symbol = cols[0].trim();
                String name   = cols[1].trim();

                /* 유효 티커: 영문자만, 1~7자, 공백 없음 */
                if (symbol.isEmpty() || symbol.length() > 7
                        || !symbol.matches("[A-Za-z]{1,7}")) continue;

                /* 테스트 종목 스킵 */
                boolean testIssue = isNasdaqFile
                        ? (cols.length > 3 && YnUtils.Y.equals(cols[3].trim()))
                        : (cols.length > 6 && YnUtils.Y.equals(cols[6].trim()));
                if (testIssue) continue;

                /* ETF 여부: nasdaqlisted.txt 는 cols[6], otherlisted.txt 는 cols[4] */
                boolean isEtf = isNasdaqFile
                        ? (cols.length > 6 && YnUtils.Y.equals(cols[6].trim()))
                        : (cols.length > 4 && YnUtils.Y.equals(cols[4].trim()));
                String stockType = isEtf ? StockType.ETF.value() : StockType.STOCK.value();

                String market;
                if (isNasdaqFile) {
                    market = Market.NASDAQ.value();
                } else {
                    market = switch (cols[2].trim()) {
                        case "N" -> Market.NYSE.value();
                        case "A" -> Market.AMEX.value();
                        case "P" -> Market.NYSE_ARCA.value();
                        default  -> Country.US.value();
                    };
                }

                batch.add(new Object[]{ symbol, "", cap(name, 149), market, Country.US.value(), stockType, now });
            }

            if (!batch.isEmpty()) {
                batchUpsert(batch);
                String label = isNasdaqFile ? "NASDAQ" : "NYSE/AMEX";
                log.info("[StockMasterSyncService] {} 동기화: {}건", label, batch.size());
            }
            return batch.size();
        } catch (Exception e) {
            log.error("[StockMasterSyncService] Nasdaq FTP 동기화 실패 ({}): {}", path, e.getMessage());
            return 0;
        }
    }

    /* ── PostgreSQL 배치 upsert (500건씩) ── */
    private void batchUpsert(List<Object[]> batch) {
        int chunkSize = 500;
        for (int i = 0; i < batch.size(); i += chunkSize) {
            List<Object[]> chunk = batch.subList(i, Math.min(i + chunkSize, batch.size()));
            jdbcTemplate.batchUpdate(UPSERT_SQL, chunk);
        }
    }

    public long countListed() { return stockMasterRepository.countByUseYn(YnUtils.Y); }

    private String cap(String s, int max) { return s.length() > max ? s.substring(0, max) : s; }

    static boolean isKrEtfName(String name) {
        for (String prefix : KR_ETF_BRAND_PREFIXES) {
            if (name.startsWith(prefix)) return true;
        }
        for (String brand : KR_ETF_WORD_BRANDS) {
            if (name.startsWith(brand + " ")) return true;
        }
        return false;
    }
}
