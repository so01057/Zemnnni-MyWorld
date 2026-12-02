/**
 * @작성자 : jaemin.shin
 * @파일명 : AdminSettingController
 * @작성일 : 2026-07-31
 * @설명 : 재기동 없이 런타임에 바꿀 수 있는 시스템 설정(리프레시 토큰 만료일 등)을
 *         관리자가 admin-ui에서 조회/수정하는 REST API 컨트롤러.
 */
package com.zemnnni.auth.domain.setting.controller;

import com.zemnnni.auth.domain.setting.dto.SystemSettingResponse;
import com.zemnnni.auth.domain.setting.dto.SystemSettingUpdateRequest;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users/admin/settings")
public class AdminSettingController {

    private final SystemSettingService settingService;

    public AdminSettingController(SystemSettingService settingService) {
        this.settingService = settingService;
    }

    @GetMapping
    public ApiResponse<List<SystemSettingResponse>> list(@AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        return ApiResponse.success(settingService.getAll());
    }

    @PutMapping("/{key}")
    public ApiResponse<SystemSettingResponse> update(
            @PathVariable("key") final String key,
            @RequestBody final SystemSettingUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        return ApiResponse.success(settingService.update(key, request.getValue(), authUser.getId()));
    }

    private void requireAdmin(final AuthUser authUser) {
        if (authUser == null || !authUser.isAdmin()) {
            throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        }
    }
}
