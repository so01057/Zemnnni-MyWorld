package com.zemnnni.auth.domain.auth.toss.controller;

import com.zemnnni.auth.domain.auth.toss.service.TossVerificationService;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;

import org.springframework.web.bind.annotation.*;

import java.util.Map;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@RestController
@RequestMapping("/api/v1/auth/toss")
public class TossVerificationController {

    private final TossVerificationService tossService;

    public TossVerificationController(TossVerificationService tossService) {
        this.tossService = tossService;
    }

    /**
     * 본인인증 세션 요청 — Toss identityVerificationId 반환
     * 프론트엔드가 이 ID로 Toss 위젯 초기화
     */
    @PostMapping("/request")
    public ApiResponse<Map<String, String>> request(
            @RequestParam(required = false) String callbackUrl,
            @AuthenticationPrincipal final AuthUser authUser) {
        String userId = (authUser != null) ? authUser.getId() : null;
        return ApiResponse.success(tossService.requestVerification(userId, callbackUrl));
    }

    /**
     * 프론트엔드 인증 완료 후 결과 확인 저장
     * 로그인된 사용자의 identity_verified 플래그를 'Y' 로 업데이트
     */
    @PostMapping("/confirm")
    public ApiResponse<Map<String, Object>> confirm(
            @RequestParam String identityVerificationId,
            @AuthenticationPrincipal final AuthUser authUser) {
        String userId = (authUser != null) ? authUser.getId() : null;
        return ApiResponse.success(tossService.confirmVerification(identityVerificationId, userId));
    }
}
