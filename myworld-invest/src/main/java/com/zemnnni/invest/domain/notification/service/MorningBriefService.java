/**
 * @작성자 : jaemin.shin
 * @파일명 : MorningBriefService
 * @작성일 : 2026-06-26
 * @설명 : 모닝 브리핑 콘텐츠 생성 서비스
 *         보유/관심 종목의 현재가·당일 고가·저가·등락률을 텍스트/HTML 양식으로 생성.
 */
package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.invest.domain.dashboard.dto.DashboardResponse;
import com.zemnnni.invest.domain.dashboard.service.DashboardService;
import com.zemnnni.invest.domain.notification.entity.InvWatchStock;
import com.zemnnni.invest.domain.stock.dto.StockQuote;
import com.zemnnni.invest.domain.stock.service.StockDetailService;
import lombok.extern.slf4j.Slf4j;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.*;
import java.util.stream.Collectors;

@Slf4j
public class MorningBriefService {

    private final DashboardService     dashboardService;
    private final StockDetailService   stockDetailService;

    public MorningBriefService(DashboardService dashboardService,
                                StockDetailService stockDetailService) {
        this.dashboardService   = dashboardService;
        this.stockDetailService = stockDetailService;
    }

    /* 카카오톡용 텍스트 브리핑 */
    public String buildKakaoText(String userId, List<InvWatchStock> watchList) {
        BriefData data = buildData(userId, watchList);
        StringBuilder sb = new StringBuilder();

        sb.append("📊 모닝 브리핑 · ").append(LocalDate.now()).append("\n\n");

        /* ── 포트폴리오 요약 ── */
        sb.append("▶ 포트폴리오 요약\n");
        sb.append("  총 자산  ").append(formatKrw(data.totalAsset)).append("원\n");
        sb.append("  평가손익 ").append(signStr(data.totalProfit)).append(formatKrw(Math.abs(data.totalProfit)))
          .append("원 (").append(signStr(data.totalProfitRate)).append(String.format("%.2f", Math.abs(data.totalProfitRate))).append("%)\n\n");

        /* ── 보유 종목 ── */
        if (!data.holdings.isEmpty()) {
            sb.append("▶ 보유 종목\n");
            data.holdings.stream()
                    .sorted(Comparator.comparingDouble(s -> -Math.abs(s.changeRate)))
                    .limit(8)
                    .forEach(s -> {
                        String arrow = s.changeRate >= 0 ? "▲" : "▼";
                        sb.append("  ").append(arrow).append(" ")
                          .append(s.name).append(" (").append(s.code).append(") ")
                          .append(s.priceStr).append("  ")
                          .append(String.format("%+.2f%%", s.changeRate)).append("\n")
                          .append("      고 ").append(s.highStr).append(" · 저 ").append(s.lowStr).append("\n");
                    });
            sb.append("\n");
        }

        /* ── 관심 종목 ── */
        if (!data.watches.isEmpty()) {
            sb.append("▶ 관심 종목\n");
            data.watches.forEach(s -> {
                String arrow = s.changeRate >= 0 ? "▲" : "▼";
                sb.append("  ").append(arrow).append(" ")
                  .append(s.name).append(" (").append(s.code).append(") ")
                  .append(s.priceStr).append("  ")
                  .append(String.format("%+.2f%%", s.changeRate)).append("\n")
                  .append("      고 ").append(s.highStr).append(" · 저 ").append(s.lowStr).append("\n");
            });
        }

        return sb.toString().trim();
    }

    /* Gmail용 HTML 브리핑 */
    public String buildHtmlEmail(String userId, List<InvWatchStock> watchList) {
        BriefData data = buildData(userId, watchList);
        StringBuilder sb = new StringBuilder();

        sb.append("<html><body style='font-family:sans-serif;max-width:600px;margin:0 auto;color:#1a1a1a;'>");
        sb.append("<h2 style='color:#3172E0;border-bottom:2px solid #3172E0;padding-bottom:8px;'>")
          .append("📊 모닝 브리핑 · ").append(LocalDate.now()).append("</h2>");

        /* 포트폴리오 요약 */
        String profitColor = data.totalProfit >= 0 ? "#E03131" : "#3172E0";
        sb.append("<div style='background:#F0F2F5;border-radius:8px;padding:16px;margin:16px 0;'>")
          .append("<h3 style='margin:0 0 8px;font-size:14px;color:#666;'>포트폴리오 요약</h3>")
          .append("<div style='font-size:20px;font-weight:700;'>").append(formatKrw(data.totalAsset)).append("원</div>")
          .append("<div style='font-size:14px;color:").append(profitColor).append(";margin-top:4px;'>")
          .append(signStr(data.totalProfit)).append(formatKrw(Math.abs(data.totalProfit)))
          .append("원 (").append(signStr(data.totalProfitRate))
          .append(String.format("%.2f", Math.abs(data.totalProfitRate))).append("%)")
          .append("</div></div>");

        /* 보유 종목 */
        if (!data.holdings.isEmpty()) {
            sb.append("<h3 style='color:#333;font-size:15px;'>보유 종목</h3>");
            sb.append("<table style='width:100%;border-collapse:collapse;font-size:13px;'>");
            sb.append("<tr style='background:#F0F2F5;'><th style='padding:8px;text-align:left;'>종목</th>")
              .append("<th style='padding:8px;text-align:right;'>현재가</th>")
              .append("<th style='padding:8px;text-align:right;'>고가</th>")
              .append("<th style='padding:8px;text-align:right;'>저가</th>")
              .append("<th style='padding:8px;text-align:right;'>등락</th></tr>");
            data.holdings.stream()
                    .sorted(Comparator.comparingDouble(s -> -Math.abs(s.changeRate)))
                    .limit(10)
                    .forEach(s -> {
                        String color = s.changeRate >= 0 ? "#E03131" : "#3172E0";
                        sb.append("<tr style='border-bottom:1px solid #eee;'>")
                          .append("<td style='padding:8px;'>").append(s.flag).append(" <b>").append(s.name).append("</b> <small style='color:#888;'>").append(s.code).append("</small></td>")
                          .append("<td style='padding:8px;text-align:right;font-family:monospace;'>").append(s.priceStr).append("</td>")
                          .append("<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>").append(s.highStr).append("</td>")
                          .append("<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>").append(s.lowStr).append("</td>")
                          .append("<td style='padding:8px;text-align:right;color:").append(color).append(";font-weight:700;'>").append(String.format("%+.2f%%", s.changeRate)).append("</td>")
                          .append("</tr>");
                    });
            sb.append("</table>");
        }

        /* 관심 종목 */
        if (!data.watches.isEmpty()) {
            sb.append("<h3 style='color:#333;font-size:15px;margin-top:20px;'>관심 종목</h3>");
            sb.append("<table style='width:100%;border-collapse:collapse;font-size:13px;'>");
            sb.append("<tr style='background:#F0F2F5;'><th style='padding:8px;text-align:left;'>종목</th>")
              .append("<th style='padding:8px;text-align:right;'>현재가</th>")
              .append("<th style='padding:8px;text-align:right;'>고가</th>")
              .append("<th style='padding:8px;text-align:right;'>저가</th>")
              .append("<th style='padding:8px;text-align:right;'>등락</th></tr>");
            data.watches.forEach(s -> {
                String color = s.changeRate >= 0 ? "#E03131" : "#3172E0";
                sb.append("<tr style='border-bottom:1px solid #eee;'>")
                  .append("<td style='padding:8px;'>").append(s.flag).append(" <b>").append(s.name).append("</b> <small style='color:#888;'>").append(s.code).append("</small></td>")
                  .append("<td style='padding:8px;text-align:right;font-family:monospace;'>").append(s.priceStr).append("</td>")
                  .append("<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>").append(s.highStr).append("</td>")
                  .append("<td style='padding:8px;text-align:right;font-family:monospace;color:#888;'>").append(s.lowStr).append("</td>")
                  .append("<td style='padding:8px;text-align:right;color:").append(color).append(";font-weight:700;'>").append(String.format("%+.2f%%", s.changeRate)).append("</td>")
                  .append("</tr>");
            });
            sb.append("</table>");
        }

        sb.append("<p style='color:#888;font-size:11px;margin-top:24px;'>myworld Invest · 자동 발송</p>");
        sb.append("</body></html>");
        return sb.toString();
    }

    /* ── 내부 데이터 구조 ── */
    private BriefData buildData(String userId, List<InvWatchStock> watchList) {
        BriefData data = new BriefData();

        /* 이 알림에 선택된 종목 코드 (보유 종목도 선택된 것만 노출 — 알림마다 독립적으로 종목 선택) */
        Set<String> selectedCodes = watchList.stream()
                .map(InvWatchStock::getStockCode)
                .collect(Collectors.toSet());

        /* 포트폴리오 총자산/평가손익은 계좌 전체 기준, 종목별 리스트만 선택된 종목으로 한정 */
        try {
            DashboardResponse dash = dashboardService.buildDashboard(userId);
            data.totalAsset      = dash.getTotalEvaluation() != null ? dash.getTotalEvaluation().doubleValue() : 0;
            data.totalProfit     = dash.getTotalProfit() != null ? dash.getTotalProfit().doubleValue() : 0;
            data.totalProfitRate = dash.getTotalProfitRate() != null ? dash.getTotalProfitRate().doubleValue() : 0;

            /* 선택된 보유 종목별 등락 */
            if (dash.getPositions() != null) {
                for (DashboardResponse.PositionItem p : dash.getPositions()) {
                    if (!selectedCodes.contains(p.getStockCode())) continue;
                    StockSummary s = fetchStockSummary(p.getStockCode(), p.getStockName(), p.getCurrency());
                    data.holdings.add(s);
                }
            }
        } catch (Exception e) {
            log.warn("[MorningBriefService] 포트폴리오 조회 실패 - userId: {}: {}", userId, e.getMessage());
        }

        Set<String> heldCodes = data.holdings.stream().map(s -> s.code).collect(Collectors.toSet());

        /* 관심 종목 (보유 종목으로 이미 표시된 건 중복 표시하지 않음) */
        for (InvWatchStock w : watchList) {
            if (heldCodes.contains(w.getStockCode())) continue;
            try {
                StockSummary s = fetchStockSummary(w.getStockCode(), w.getStockName(), "US".equals(w.getCountry()) ? "USD" : "KRW");
                data.watches.add(s);
            } catch (Exception e) {
                log.debug("[MorningBriefService] 관심 종목 조회 실패 - {}: {}", w.getStockCode(), e.getMessage());
            }
        }

        return data;
    }

    private StockSummary fetchStockSummary(String code, String name, String currency) {
        StockQuote quote = stockDetailService.getQuote(code);
        boolean isUs = "USD".equals(currency);
        double current   = quote.getCurrentPrice() != null ? quote.getCurrentPrice().doubleValue() : 0;
        double prevClose = quote.getPrevClosePrice() != null ? quote.getPrevClosePrice().doubleValue() : 0;
        double high      = quote.getHighPrice() != null ? quote.getHighPrice().doubleValue() : 0;
        double low       = quote.getLowPrice() != null ? quote.getLowPrice().doubleValue() : 0;
        double change    = prevClose > 0 ? (current - prevClose) / prevClose * 100 : 0;
        double pChange   = quote.getPriceChangeRate() != null ? quote.getPriceChangeRate().doubleValue() : change;

        StockSummary s = new StockSummary();
        s.code       = code;
        s.name       = name != null ? name : code;
        s.changeRate = pChange;
        s.flag       = isUs ? "🇺🇸" : "🇰🇷";
        s.priceStr   = formatPrice(current, isUs);
        s.highStr    = high > 0 ? formatPrice(high, isUs) : "-";
        s.lowStr     = low  > 0 ? formatPrice(low,  isUs) : "-";
        return s;
    }

    private static String formatPrice(double v, boolean isUs) {
        return isUs ? String.format("$%.2f", v) : String.format("%,.0f원", v);
    }

    private static String formatKrw(double v) {
        return String.format("%,.0f", v);
    }

    private static String signStr(double v) {
        return v >= 0 ? "+" : "-";
    }

    /* 내부 DTO */
    private static class BriefData {
        double totalAsset;
        double totalProfit;
        double totalProfitRate;
        List<StockSummary> holdings = new ArrayList<>();
        List<StockSummary> watches  = new ArrayList<>();
    }

    private static class StockSummary {
        String code;
        String name;
        double changeRate;
        String flag;
        String priceStr;
        String highStr;
        String lowStr;
    }
}
