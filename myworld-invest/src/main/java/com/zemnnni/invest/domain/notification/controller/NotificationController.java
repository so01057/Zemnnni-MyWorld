/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationController
 * @작성일 : 2026-06-26
 * @설명 : 알림 설정 + 관심 종목 API + 카카오 OAuth 콜백
 */
package com.zemnnni.invest.domain.notification.controller;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.notification.dto.*;
import com.zemnnni.invest.domain.notification.service.KakaoConnectService;
import com.zemnnni.invest.domain.notification.service.MorningBriefScheduler;
import com.zemnnni.invest.domain.notification.service.NotificationSettingService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import java.util.Map;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.invest.global.exception.InvestErrorCode;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/notification")
public class NotificationController {

    private final NotificationSettingService notificationSettingService;
    private final KakaoConnectService        kakaoConnectService;
    private final MorningBriefScheduler      morningBriefScheduler;

    @Value("${invest.kakao.frontend-url:}")
    private String frontendUrl;

    public NotificationController(NotificationSettingService notificationSettingService,
                                   KakaoConnectService kakaoConnectService,
                                   MorningBriefScheduler morningBriefScheduler) {
        this.notificationSettingService = notificationSettingService;
        this.kakaoConnectService        = kakaoConnectService;
        this.morningBriefScheduler      = morningBriefScheduler;
    }

    /* ── 알림 설정 목록 조회 ── */
    @GetMapping("/settings")
    public ApiResponse<List<NotificationSettingResponse>> getSettings(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(notificationSettingService.getSettings(authUser.getId()));
    }

    /* ── 알림 설정 추가 ── */
    @PostMapping("/settings")
    public ApiResponse<NotificationSettingResponse> createSetting(@AuthenticationPrincipal final AuthUser authUser,
                                                                    @RequestBody NotificationSettingRequest req) {
        return ApiResponse.success(notificationSettingService.createSetting(authUser.getId(), req));
    }

    /* ── 알림 설정 수정 ── */
    @PutMapping("/settings/{id}")
    public ApiResponse<NotificationSettingResponse> updateSetting(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id,
                                                                    @RequestBody NotificationSettingRequest req) {
        return ApiResponse.success(notificationSettingService.updateSetting(authUser.getId(), id, req));
    }

    /* ── 알림 설정 삭제 ── */
    @DeleteMapping("/settings/{id}")
    public ApiResponse<Void> deleteSetting(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id) {
        notificationSettingService.deleteSetting(authUser.getId(), id);
        return ApiResponse.success(null);
    }

    /* ── 알림별 선택 종목 목록 ── */
    @GetMapping("/settings/{id}/watchlist")
    public ApiResponse<List<WatchStockResponse>> getWatchList(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id) {
        return ApiResponse.success(notificationSettingService.getWatchList(id));
    }

    /* ── 알림별 종목 추가/갱신 ── */
    @PostMapping("/settings/{id}/watchlist")
    public ApiResponse<WatchStockResponse> addWatchStock(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id,
                                                          @RequestBody WatchStockRequest req) {
        return ApiResponse.success(notificationSettingService.addOrUpdateWatchStock(authUser.getId(), id, req));
    }

    /* ── 알림별 종목 삭제 ── */
    @DeleteMapping("/settings/{id}/watchlist/{stockId}")
    public ApiResponse<Void> deleteWatchStock(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id, @PathVariable String stockId) {
        notificationSettingService.deleteWatchStock(authUser.getId(), id, stockId);
        return ApiResponse.success(null);
    }

    /* ── 카카오 OAuth URL 반환 ── */
    @GetMapping("/kakao/auth-url")
    public ApiResponse<KakaoAuthUrlResponse> getKakaoAuthUrl(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(new KakaoAuthUrlResponse(kakaoConnectService.createAuthUrl(authUser.getId())));
    }

    /* ── 카카오 OAuth 콜백 ── */
    /* 공개: 카카오 OAuth 리다이렉트 콜백(브라우저 이동이라 토큰 없음, 게이트웨이 화이트리스트) */
    @PreAuthorize("permitAll()")
    @GetMapping("/kakao/callback")
    public void kakaoCallback(@RequestParam String code,
                               @RequestParam(required = false) String state,
                               jakarta.servlet.http.HttpServletResponse response) throws Exception {
        /* 브라우저 리다이렉트 흐름이라 실패해도 에러 응답 대신 프론트로 결과를 돌려보낸다 */
        KakaoConnectService.ConnectResult result;
        try {
            result = kakaoConnectService.connect(code, state);
        } catch (Exception e) {
            log.error("[NotificationController] 카카오 콜백 처리 실패", e);
            result = KakaoConnectService.ConnectResult.ERROR;
        }
        response.sendRedirect(frontendUrl + "?kakao=" + result.redirectValue());
    }

    /* ── 카카오 연결 해제 ── */
    @PostMapping("/kakao/disconnect")
    public ApiResponse<Void> disconnectKakao(@AuthenticationPrincipal final AuthUser authUser) {
        kakaoConnectService.disconnect(authUser.getId());
        return ApiResponse.success(null);
    }

    /* ── 테스트 즉시 발송 ── */
    @PostMapping("/settings/{id}/test")
    public ApiResponse<Map<String, String>> sendTest(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id) {
        try {
            morningBriefScheduler.dispatchNow(authUser.getId(), id);
            log.info("[NotificationController] 테스트 발송 완료 - userId: {}, settingId: {}", authUser.getId(), id);
            return ApiResponse.success(Map.of("result", "ok", "message", "설정된 채널로 테스트 발송했습니다."));
        } catch (ZemnnniException e) {
            throw e;
        } catch (Exception e) {
            /* 원인은 공통 예외 핸들러가 ERROR 로그(스택 포함)로 남긴다 */
            throw new ZemnnniException(InvestErrorCode.NOTIFICATION_SEND_FAILED, e);
        }
    }
}
