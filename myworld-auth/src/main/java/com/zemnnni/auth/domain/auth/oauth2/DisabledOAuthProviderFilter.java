package com.zemnnni.auth.domain.auth.oauth2;

import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.web.util.matcher.AntPathRequestMatcher;
import org.springframework.security.web.util.matcher.RequestMatcher;
import org.springframework.web.filter.OncePerRequestFilter;
import org.springframework.web.util.UriComponentsBuilder;

import java.io.IOException;

/**
 * @작성자 : zemnnni
 * @파일명 : DisabledOAuthProviderFilter
 * @작성일 : 2026-12-25
 * @설명 : 꺼졌거나 모르는 제공자로 소셜 로그인을 시작하면(/oauth2/authorization/{provider}) 로그인 화면으로 돌려보낸다.
 *         그대로 두면 Spring Security가 500을 보내 브라우저에 기본 오류 화면이 뜬다(T-84a).
 *         주소에는 고정된 안내 코드만 싣고, 요청에 든 제공자 이름은 주소와 로그에 옮기지 않는다
 */
@Slf4j
public class DisabledOAuthProviderFilter extends OncePerRequestFilter {

    /* 로그인 화면이 읽는 안내 코드: "지금은 이 방법으로 로그인할 수 없어요" */
    public static final String ERROR_PARAM = "error";
    public static final String PROVIDER_UNAVAILABLE = "oauth_provider_unavailable";

    private static final String REGISTRATION_ID = "registrationId";

    private final RequestMatcher authorizationRequest =
            new AntPathRequestMatcher("/oauth2/authorization/{" + REGISTRATION_ID + "}");
    private final OAuthProviderRegistry providerRegistry;
    private final String loginScreenUrl;

    public DisabledOAuthProviderFilter(final OAuthProviderRegistry providerRegistry, final String authUiUrl) {
        this.providerRegistry = providerRegistry;
        this.loginScreenUrl = UriComponentsBuilder.fromHttpUrl(authUiUrl)
                .queryParam(ERROR_PARAM, PROVIDER_UNAVAILABLE)
                .build().toUriString();
    }

    @Override
    protected void doFilterInternal(final HttpServletRequest request, final HttpServletResponse response,
                                    final FilterChain chain) throws ServletException, IOException {
        RequestMatcher.MatchResult match = authorizationRequest.matcher(request);
        if (match.isMatch() && !providerRegistry.isEnabled(match.getVariables().get(REGISTRATION_ID))) {
            log.info("[DisabledOAuthProviderFilter] 꺼졌거나 모르는 제공자로 소셜 로그인을 시작해 로그인 화면으로 돌려보냄");
            response.sendRedirect(loginScreenUrl);
            return;
        }
        chain.doFilter(request, response);
    }
}
