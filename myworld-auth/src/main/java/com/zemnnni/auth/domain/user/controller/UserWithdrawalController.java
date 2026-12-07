package com.zemnnni.auth.domain.user.controller;

import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.user.dto.WithdrawalInfoResponse;
import com.zemnnni.auth.domain.user.dto.WithdrawalRequest;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.response.ApiResponse;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalController
 * @작성일 : 2026-12-07
 * @설명 : 회원 본인 탈퇴. 탈퇴 안내 조회와 탈퇴 실행. 탈퇴하면 SSO 쿠키도 지운다 (DM-1)
 */
@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users/me/withdrawal")
public class UserWithdrawalController {

    private final UserWithdrawalService userWithdrawalService;
    private final AuthCookieWriter cookieWriter;

    public UserWithdrawalController(UserWithdrawalService userWithdrawalService, AuthCookieWriter cookieWriter) {
        this.userWithdrawalService = userWithdrawalService;
        this.cookieWriter = cookieWriter;
    }

    @GetMapping
    public ApiResponse<WithdrawalInfoResponse> info(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(userWithdrawalService.getSelfWithdrawalInfo(authUser.getId()));
    }

    @PostMapping
    public ApiResponse<Void> withdraw(@AuthenticationPrincipal final AuthUser authUser,
                                      @RequestBody final WithdrawalRequest request,
                                      final HttpServletResponse response) {
        userWithdrawalService.withdrawSelf(authUser.getId(), request);
        cookieWriter.clearAuthCookies(response);
        log.info("[UserWithdrawalController] 본인 탈퇴 완료 - 쿠키 만료 - userId: {}", authUser.getId());
        return ApiResponse.success(null);
    }
}
