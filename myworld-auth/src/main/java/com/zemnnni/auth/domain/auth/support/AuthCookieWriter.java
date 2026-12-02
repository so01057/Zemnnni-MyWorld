/**
 * @작성자 : jaemin.shin
 * @파일명 : AuthCookieWriter
 * @작성일 : 2026-07-31
 * @설명 : accessToken/refreshToken 쿠키 발급 로직을 한 곳에 모음 - AuthController(ID/PW 로그인)와
 *         OAuthPendingController(OAuth 로그인) 양쪽이 동일한 쿠키를 동일한 방식으로 내려주도록.
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import jakarta.servlet.http.Cookie;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.http.HttpHeaders;
import org.springframework.http.ResponseCookie;
import org.springframework.stereotype.Component;

@Component
public class AuthCookieWriter {

    /* 예전에 발급하던 accessToken 쿠키. 이제 발급하지 않고(JWT는 Bearer로만, 검증은 게이트웨이만),
       브라우저에 남은 것을 로그아웃 때 지우려고 이름만 둔다. */
    public static final String LEGACY_ACCESS_COOKIE_NAME = "accessToken";
    public static final String REFRESH_COOKIE_NAME = "refreshToken";

    private final RefreshTokenService refreshTokenService;

    public AuthCookieWriter(RefreshTokenService refreshTokenService) {
        this.refreshTokenService = refreshTokenService;
    }

    /* SameSite=Strict까지 지정하려면 jakarta.servlet.http.Cookie가 아니라 Spring의 ResponseCookie로
       Set-Cookie 헤더를 직접 조립해야 함(Strict라도 이 쿠키를 쓰는 fetch가 전부 같은 루트 도메인
       (zemnnni.com)의 서브도메인끼리라 same-site로 취급되어 문제 없음) */
    public void setRefreshCookie(final HttpServletResponse response, final String refreshToken) {
        final int maxAgeSeconds = refreshTokenService.getExpiryDays() * 24 * 60 * 60;
        ResponseCookie cookie = ResponseCookie.from(REFRESH_COOKIE_NAME, refreshToken)
                .httpOnly(true)
                .secure(true)
                .path("/")
                .maxAge(maxAgeSeconds)
                .sameSite("Strict")
                .build();
        response.addHeader(HttpHeaders.SET_COOKIE, cookie.toString());
    }

    public void clearAuthCookies(final HttpServletResponse response) {
        clearCookie(response, LEGACY_ACCESS_COOKIE_NAME);
        clearCookie(response, REFRESH_COOKIE_NAME);
    }

    private void clearCookie(final HttpServletResponse response, final String name) {
        Cookie cookie = new Cookie(name, "");
        cookie.setHttpOnly(true);
        cookie.setPath("/");
        cookie.setMaxAge(0);
        response.addCookie(cookie);
    }
}
