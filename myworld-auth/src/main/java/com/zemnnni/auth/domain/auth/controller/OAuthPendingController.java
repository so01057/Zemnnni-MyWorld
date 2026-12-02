/**
 * @작성자 : jaemin.shin
 * @파일명 : OAuthPendingController
 * @작성일 : 2026-06-26
 * @설명 : OAuth 인증 완료 후 사용자 확인/가입 처리 엔드포인트
 *         pending token 교환 방식으로 JWT 발급 (바로 로그인 없이 사용자 확인 단계 추가)
 */
package com.zemnnni.auth.domain.auth.controller;

import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthConnectionResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.service.OAuthPendingService;
import com.zemnnni.auth.domain.auth.service.OAuthPendingService.OAuthLoginResult;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.response.ApiResponse;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

import java.util.List;

@RestController
@RequestMapping("/api/v1/auth/oauth")
public class OAuthPendingController {

    private final OAuthPendingService oauthPendingService;
    private final AuthCookieWriter cookieWriter;

    public OAuthPendingController(OAuthPendingService oauthPendingService, AuthCookieWriter cookieWriter) {
        this.oauthPendingService = oauthPendingService;
        this.cookieWriter = cookieWriter;
    }

    /* ── pending 정보 조회 (프론트 확인 화면에 표시할 데이터) ── */
    @GetMapping("/pending/{token}")
    public ApiResponse<OAuthPendingResponse> getPending(@PathVariable final String token) {
        return ApiResponse.success(oauthPendingService.getPending(token));
    }

    /* ── 기존 통합계정으로 로그인 확인 ── */
    @PostMapping("/confirm/{token}")
    public ApiResponse<LoginResponse> confirm(@PathVariable final String token, final HttpServletResponse response) {
        return ApiResponse.success(issueSessionCookies(oauthPendingService.confirm(token), response));
    }

    /* ── 신규 통합계정 가입 후 로그인 ── */
    @PostMapping("/register")
    public ApiResponse<LoginResponse> register(@RequestBody final OAuthRegisterRequest request, final HttpServletResponse response) {
        return ApiResponse.success(issueSessionCookies(oauthPendingService.register(request), response));
    }

    /* ID/PW 로그인(AuthController)과 동일하게 refreshToken(장수명, 세션 연장용) 쿠키를 발급한다.
       액세스 토큰은 응답 본문으로만 돌려주고, 클라이언트가 Bearer로 게이트웨이에 보낸다. */
    private LoginResponse issueSessionCookies(final OAuthLoginResult result, final HttpServletResponse response) {
        cookieWriter.setRefreshCookie(response, result.refreshToken());
        return result.body();
    }

    /* ── 내 OAuth 연동 현황 조회 (로그인 후) ── */
    @PreAuthorize("isAuthenticated()")
    @GetMapping("/connections")
    public ApiResponse<List<OAuthConnectionResponse>> myConnections(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(oauthPendingService.getConnections(authUser.getId()));
    }
}
