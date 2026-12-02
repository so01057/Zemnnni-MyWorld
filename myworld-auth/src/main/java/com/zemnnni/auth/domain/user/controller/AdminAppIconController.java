package com.zemnnni.auth.domain.user.controller;

import com.zemnnni.auth.domain.user.dto.UserAppIconResponse;
import com.zemnnni.auth.domain.user.service.UserAppIconService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.multipart.MultipartFile;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;

/**
 * [AdminAppIconController] 관리자가 앱별 전역 기본 PWA 아이콘을 설정하는 REST API 컨트롤러 클래스.
 *
 * <p>사용자별 커스텀 아이콘(UserAppIconController)이 없는 사용자에게 대신 노출되는 앱 단위
 * 기본 아이콘 - 사용자에게 개별 업로드를 맡기기엔 과한 앱(plan 등)을 위한 관리자 전용 기능.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-28
 */
@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users/admin/apps/{appKey}/icon")
public class AdminAppIconController {

    private final UserAppIconService userAppIconService;

    public AdminAppIconController(UserAppIconService userAppIconService) {
        this.userAppIconService = userAppIconService;
    }

    @GetMapping
    public ApiResponse<UserAppIconResponse> getGlobalIcon(
            @PathVariable("appKey") final String appKey,
            @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        return ApiResponse.success(userAppIconService.getGlobalIcon(appKey));
    }

    @PostMapping(consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<UserAppIconResponse> uploadGlobalIcon(
            @PathVariable("appKey") final String appKey,
            @RequestParam("file") final MultipartFile file,
            @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        log.info("[AdminAppIconController] 전역 기본 아이콘 업로드 요청 - App: {}, Admin: {}", appKey, authUser.getId());
        return ApiResponse.success(userAppIconService.uploadGlobalIcon(appKey, file, authUser.getId()));
    }

    @DeleteMapping
    public ApiResponse<Void> deleteGlobalIcon(
            @PathVariable("appKey") final String appKey,
            @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        log.info("[AdminAppIconController] 전역 기본 아이콘 삭제 요청 - App: {}, Admin: {}", appKey, authUser.getId());
        userAppIconService.deleteGlobalIcon(appKey);
        return ApiResponse.success(null);
    }

    private void requireAdmin(final AuthUser authUser) {
        if (authUser == null || !authUser.isAdmin()) {
            throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        }
    }
}
