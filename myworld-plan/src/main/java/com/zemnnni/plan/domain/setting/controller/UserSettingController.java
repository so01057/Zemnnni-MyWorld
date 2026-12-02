package com.zemnnni.plan.domain.setting.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.setting.dto.UserSettingResponse;
import com.zemnnni.plan.domain.setting.dto.UserSettingUpdateRequest;
import com.zemnnni.plan.domain.setting.service.UserSettingService;
import org.springframework.web.bind.annotation.*;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/* 사용자별 캘린더 개인화 설정 - 로그인 필요(default-level: AUTHENTICATED) */
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/settings")
public class UserSettingController {

    private final UserSettingService userSettingService;

    public UserSettingController(UserSettingService userSettingService) {
        this.userSettingService = userSettingService;
    }

    @GetMapping
    public ApiResponse<UserSettingResponse> getSettings(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(userSettingService.getSettings(authUser.getId()));
    }

    @PutMapping
    public ApiResponse<UserSettingResponse> updateSettings(
            @RequestBody final UserSettingUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(userSettingService.updateSettings(request, authUser.getId()));
    }
}
