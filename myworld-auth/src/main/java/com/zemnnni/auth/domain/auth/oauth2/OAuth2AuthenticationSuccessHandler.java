/**
 * @작성자 : jaemin.shin
 * @파일명 : OAuth2AuthenticationSuccessHandler
 * @작성일 : 2026-06-26
 * @설명 : OAuth2 인증 성공 후 pending 토큰과 status를 auth-ui로 전달하고, 대기 정보를 이 브라우저에 묶는 쿠키를 내린다
 *         바로 JWT 발급 없이 사용자 확인/가입 화면으로 안내
 */
package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.security.core.Authentication;
import org.springframework.security.oauth2.core.user.OAuth2User;
import org.springframework.security.web.authentication.SimpleUrlAuthenticationSuccessHandler;
import org.springframework.stereotype.Component;
import org.springframework.web.util.UriComponentsBuilder;

import java.io.IOException;

@Slf4j
@Component
public class OAuth2AuthenticationSuccessHandler extends SimpleUrlAuthenticationSuccessHandler {

    private final OAuthPendingStore pendingStore;
    private final AuthCookieWriter  cookieWriter;
    private final String            authUiUrl;

    public OAuth2AuthenticationSuccessHandler(
            OAuthPendingStore pendingStore,
            AuthCookieWriter cookieWriter,
            @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") String authUiUrl) {
        this.pendingStore = pendingStore;
        this.cookieWriter = cookieWriter;
        this.authUiUrl    = authUiUrl;
    }

    @Override
    public void onAuthenticationSuccess(HttpServletRequest request,
                                        HttpServletResponse response,
                                        Authentication authentication) throws IOException {
        OAuth2User principal  = (OAuth2User) authentication.getPrincipal();
        /* String.valueOf(getAttribute(..))로 쓰면 컴파일러가 valueOf(char[])를 골라 실행 때 ClassCastException이 난다 */
        String pendingToken   = principal.getAttribute("pendingToken");

        /* 대기 정보를 지금 이 브라우저에 묶는다. 주소의 토큰만으로는 조회·확인·가입이 되지 않는다 */
        String browserKey  = pendingStore.bindBrowser(pendingToken);
        PendingEntry entry = pendingStore.get(pendingToken, browserKey);
        String status = (entry != null) ? entry.status() : "error";
        if (entry != null) {
            cookieWriter.setOauthPendingCookie(response, browserKey, OAuthPendingStore.TTL);
        }

        clearAuthenticationAttributes(request);

        String redirectUrl = UriComponentsBuilder.fromHttpUrl(authUiUrl)
                .queryParam("oauth_pending", pendingToken)
                .queryParam("status", status)
                .build().toUriString();

        log.info("[OAuth2AuthenticationSuccessHandler] pending 리다이렉트 - status: {}", status);
        getRedirectStrategy().sendRedirect(request, response, redirectUrl);
    }
}
