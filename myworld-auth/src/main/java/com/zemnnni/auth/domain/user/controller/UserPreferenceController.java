package com.zemnnni.auth.domain.user.controller;

import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceUpdateRequest;
import com.zemnnni.auth.domain.user.service.UserPreferenceService;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;

import org.springframework.web.bind.annotation.*;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/**
 * [UserPreferenceController] 사용자 글로벌 개인화 설정 제어 REST API 노출 컨트롤러 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users/me/preferences")
public class UserPreferenceController {

    private final UserPreferenceService userPreferenceService;

    /* 수동 생성자 주입 표준 */
    public UserPreferenceController(UserPreferenceService userPreferenceService) {
        this.userPreferenceService = userPreferenceService;
    }

    /**
     * 로그인된 회원 본인의 글로벌 개인화 설정을 조회합니다.
     * HTTP GET Method 적용
     *
     * @param userId 게이트웨이 전파 사용자 식별 ULID
     * @return API 공통 응답 규격 포장 완료된 개인화 설정 응답 DTO
     */
    @GetMapping
    public ApiResponse<UserPreferenceResponse> getUserPreference(
            @AuthenticationPrincipal final AuthUser authUser) {
        
        log.debug("[UserPreferenceController] 내 개인화 설정 조회 요청 수신 - User: {}", authUser.getId());

        final UserPreferenceResponse response = userPreferenceService.getUserPreference(authUser.getId());
        return ApiResponse.success(response);
    }

    /**
     * 로그인된 회원 본인의 글로벌 개인화 설정을 수정합니다 (예: 다크모드 ON/OFF).
     * HTTP PUT Method 적용
     *
     * @param request 변경 대상 설정 DTO
     * @param userId 게이트웨이 전파 사용자 식별 ULID
     * @return API 공통 응답 규격 포장 완료된 개인화 설정 응답 DTO
     */
    @PutMapping
    public ApiResponse<UserPreferenceResponse> updateUserPreference(
            @RequestBody final UserPreferenceUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        
        log.debug("[UserPreferenceController] 내 개인화 설정 수정 요청 수신 - User: {}", authUser.getId());

        final UserPreferenceResponse response = userPreferenceService.updateUserPreference(authUser.getId(), request);
        return ApiResponse.success(response);
    }
}
