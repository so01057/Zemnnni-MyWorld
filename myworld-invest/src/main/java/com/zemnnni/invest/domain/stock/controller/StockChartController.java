/**
 * @작성자 : jaemin.shin
 * @파일명 : StockChartController
 * @작성일 : 2026-06-16
 * @설명 : 종목 차트 조회 API 컨트롤러
 */
package com.zemnnni.invest.domain.stock.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.stock.dto.StockChartResponse;
import com.zemnnni.invest.domain.stock.dto.StockDetailResponse;
import com.zemnnni.invest.domain.stock.dto.StockQuote;
import com.zemnnni.invest.domain.stock.dto.StockSearchResult;
import com.zemnnni.invest.domain.stock.service.StockChartService;
import com.zemnnni.invest.domain.stock.service.StockDetailService;
import com.zemnnni.invest.domain.stock.service.StockMasterSyncService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/stocks")
public class StockChartController {

    private final StockChartService       stockChartService;
    private final StockMasterSyncService  stockMasterSyncService;
    private final StockDetailService      stockDetailService;

    public StockChartController(StockChartService stockChartService,
                                StockMasterSyncService stockMasterSyncService,
                                StockDetailService stockDetailService) {
        this.stockChartService      = stockChartService;
        this.stockMasterSyncService = stockMasterSyncService;
        this.stockDetailService     = stockDetailService;
    }

    /**
     * 종목명/코드 통합 검색
     * GET /api/v1/invest/stocks/search?q=삼성
     */
    @GetMapping("/search")
    public ApiResponse<List<StockSearchResult>> search(@RequestParam String q) {
        log.debug("[StockChartController] 종목 검색 요청 - q: {}", q);
        return ApiResponse.success(stockMasterSyncService.search(q));
    }

    /**
     * 종목 마스터 수동 동기화 (KRX + Nasdaq FTP → DB → MeiliSearch)
     * POST /api/v1/invest/stocks/sync
     */
    @PostMapping("/sync")
    public ApiResponse<String> sync(@AuthenticationPrincipal final AuthUser authUser) {
        log.info("[StockChartController] 수동 동기화 요청 - authUser.getId(): {}", authUser.getId());
        new Thread(() -> stockMasterSyncService.syncAll()).start();
        return ApiResponse.success("동기화를 시작했습니다. 수 분 후 검색에 반영됩니다.");
    }

    /**
     * 종목 일봉 차트 조회
     * GET /api/v1/invest/stocks/{stockCode}/chart?period=1M
     * period: 1M | 3M | 6M | 1Y (기본값: 1M)
     */
    /* 종목 상세 정보 (현재가·52주 고저·기본 지표) */
    @GetMapping("/{stockCode}/detail")
    public ApiResponse<StockDetailResponse> getDetail(@PathVariable String stockCode) {
        log.debug("[StockChartController] 종목 상세 조회 - stockCode: {}", stockCode);
        return ApiResponse.success(stockDetailService.getDetail(stockCode));
    }

    /* 실시간 폴링용 경량 현재가 (수 초 단위 호출) */
    @GetMapping("/{stockCode}/price")
    public ApiResponse<StockQuote> getQuote(@PathVariable String stockCode) {
        return ApiResponse.success(stockDetailService.getQuote(stockCode));
    }

    @GetMapping("/{stockCode}/chart")
    public ApiResponse<StockChartResponse> getChart(
            @PathVariable String stockCode,
            @RequestParam(defaultValue = "1M") String period,
            @AuthenticationPrincipal final AuthUser authUser) {

        log.debug("[StockChartController] 차트 조회 요청 - stockCode: {}, period: {}, authUser.getId(): {}", stockCode, period, authUser.getId());
        return ApiResponse.success(stockChartService.getChart(authUser.getId(), stockCode, period));
    }
}
