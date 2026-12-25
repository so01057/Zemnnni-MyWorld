package com.zemnnni.auth.domain.auth.controller;

import com.zemnnni.auth.domain.auth.dto.LoginRequest;
import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.service.AuthService;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.util.WebUtils;

@Slf4j
@RestController
@RequestMapping("/api/v1/auth")
public class AuthController {

    private final AuthService authService;
    private final AuthCookieWriter cookieWriter;

    public AuthController(AuthService authService, AuthCookieWriter cookieWriter) {
        this.authService = authService;
        this.cookieWriter = cookieWriter;
    }

    @PostMapping("/login")
    public ApiResponse<LoginResponse> login(@RequestBody final LoginRequest request,
                                            HttpServletResponse response) {
        /* 쓸 수 없는 값의 요청은 서비스로 넘기지 않는다. 응답은 로그인 실패와 같다 */
        if (request.hasUnusableField()) {
            throw new ZemnnniException(AuthErrorCode.LOGIN_FAILED);
        }
        log.debug("[AuthController] 로그인 API 호출 - loginId: {}", request.getLoginId());

        final AuthService.AuthTokens tokens = authService.login(request);
        cookieWriter.setRefreshCookie(response, tokens.refreshToken());

        log.info("[AuthController] 로그인 성공, 쿠키 발급 완료 - loginId: {}", request.getLoginId());
        return ApiResponse.success(tokens.response());
    }

    /* 리프레시 토큰 쿠키가 유효할 때 액세스 토큰을 재발급 — SSO 자동 리다이렉트 + 세션 연장용.
       URL/계약은 그대로 두고(프론트 trySilentLogin 변경 불필요) 내부에서 검증 대상만
       accessToken 쿠키(1시간)에서 refreshToken 쿠키(장수명)로 교체함 */
    @PostMapping("/silent")
    public ApiResponse<LoginResponse> silent(HttpServletRequest request, HttpServletResponse response) {
        final String refreshCookie = cookieValue(request, AuthCookieWriter.REFRESH_COOKIE_NAME);
        final AuthService.AuthTokens tokens = authService.refresh(refreshCookie);

        cookieWriter.setRefreshCookie(response, tokens.refreshToken());

        return ApiResponse.success(tokens.response());
    }

    /* 통합계정 전체(모든 서비스)의 토큰을 무효화한다. 사용자는 게이트웨이가 Bearer JWT를 검증하고 넣어 준
       X-User-Id로 식별하고, 토큰이 없거나 무효면 리프레시 토큰 쿠키로 찾는다. 리프레시 토큰도 전부 무효화해서
       로그아웃 후엔 세션이 연장되지 않는다. */
    @PostMapping("/logout")
    public ApiResponse<Void> logout(@RequestHeader(value = AuthConstants.HEADER_USER_ID, required = false) String userId,
                                    HttpServletRequest request, HttpServletResponse response) {
        final String refreshCookie = cookieValue(request, AuthCookieWriter.REFRESH_COOKIE_NAME);
        authService.logout(userId, refreshCookie);

        cookieWriter.clearAuthCookies(response);

        log.info("[AuthController] 로그아웃 처리 완료 - 쿠키 만료");
        return ApiResponse.success(null);
    }

    private static String cookieValue(final HttpServletRequest request, final String name) {
        Cookie cookie = WebUtils.getCookie(request, name);
        return cookie != null ? cookie.getValue() : null;
    }
}
