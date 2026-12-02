/**
 * @작성자 : jaemin.shin
 * @파일명 : DashboardController
 * @작성일 : 2026-06-15
 * @설명 : 투자 대시보드 API — REST 단건 조회 + SSE 실시간 스트림
 */
package com.zemnnni.invest.domain.dashboard.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.dashboard.dto.DashboardResponse;
import com.zemnnni.invest.domain.dashboard.service.DashboardService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.servlet.mvc.method.annotation.SseEmitter;

import java.io.IOException;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/dashboard")
public class DashboardController {

    private final DashboardService dashboardService;

    public DashboardController(DashboardService dashboardService) {
        this.dashboardService = dashboardService;
    }

    /* ── REST 단건 조회 ── */
    @GetMapping
    public ApiResponse<DashboardResponse> getDashboard(@AuthenticationPrincipal final AuthUser authUser) {
        log.info("[DashboardController] 대시보드 조회 - userId: {}", authUser.getId());
        return ApiResponse.success(dashboardService.buildDashboard(authUser.getId()));
    }

    /* ── SSE 실시간 스트림 (GET /api/v1/invest/dashboard/stream) ──
       EventSource 는 커스텀 헤더를 지원하지 않으므로
       게이트웨이에서 ?access_token=xxx 쿼리파라미터로 JWT를 추출해 인증 처리.
       30초 간격으로 최신 대시보드 데이터를 푸시한다.
       Toss 증권 API Rate Limit 고려: 30초 = 분당 최대 6회 호출 (안전)
       ─────────────────────────────────────────────────────────── */
    @GetMapping(value = "/stream", produces = MediaType.TEXT_EVENT_STREAM_VALUE)
    public SseEmitter streamDashboard(
            @AuthenticationPrincipal final AuthUser authUser,
            @RequestParam(defaultValue = "5") int interval) {
        String userId = authUser.getId();
        int safeInterval = Math.max(5, Math.min(300, interval));
        log.info("[DashboardController] SSE 스트림 연결 - userId: {}, interval: {}s", userId, safeInterval);

        SseEmitter emitter = new SseEmitter(Long.MAX_VALUE);
        AtomicBoolean closed = new AtomicBoolean(false);

        ScheduledExecutorService scheduler = Executors.newSingleThreadScheduledExecutor(r -> {
            Thread t = new Thread(r, "sse-" + userId);
            t.setDaemon(true);
            return t;
        });

        ScheduledFuture<?> task = scheduler.scheduleWithFixedDelay(() -> {
            if (closed.get()) return;
            try {
                DashboardResponse data = dashboardService.buildDashboard(userId);
                emitter.send(SseEmitter.event()
                        .name("dashboard")
                        .data(data, MediaType.APPLICATION_JSON));
                log.debug("[DashboardController] SSE 데이터 전송 완료 - userId: {}", userId);
            } catch (IOException e) {
                /* 클라이언트 연결 종료 */
                log.info("[DashboardController] SSE 클라이언트 연결 종료 - userId: {}", userId);
                emitter.complete();
            } catch (Exception e) {
                /* Toss API 오류 등 — 이번 주기 건너뛰고 다음 주기에 재시도 */
                log.warn("[DashboardController] SSE 데이터 생성 실패 - userId: {}: {}", userId, e.getMessage());
            }
        }, 0, safeInterval, TimeUnit.SECONDS);

        Runnable cleanup = () -> {
            if (closed.compareAndSet(false, true)) {
                task.cancel(true);
                scheduler.shutdownNow();
                log.info("[DashboardController] SSE 스트림 정리 완료 - userId: {}", userId);
            }
        };

        emitter.onCompletion(cleanup);
        emitter.onTimeout(cleanup);
        emitter.onError(e -> cleanup.run());

        return emitter;
    }
}
