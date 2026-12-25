package com.zemnnni.auth.domain.auth.oauth2;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.OAuth2ErrorCodes;
import org.springframework.security.web.authentication.SimpleUrlAuthenticationFailureHandler;
import org.springframework.stereotype.Component;
import org.springframework.web.util.UriComponentsBuilder;

import java.io.IOException;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuth2AuthenticationFailureHandler
 * @작성일 : 2026-12-25
 * @설명 : 소셜 로그인이 실패하면 로그인 화면(oauth2.auth-ui-url)으로 돌려보낸다. 주소에는 정해진 안내 코드만 싣는다:
 *         사용자가 소셜 쪽에서 취소하면 oauth_cancelled, 그 밖의 실패는 oauth_failed.
 *         예외 문구와 요청에서 온 값은 주소에 옮기지 않는다. 서버 로그에는 예외 종류와 OAuth2 오류 코드만 남긴다
 *         (예외 문구에는 소셜 쪽 응답이 섞일 수 있어 남기지 않는다) (T-82b)
 */
@Slf4j
@Component
public class OAuth2AuthenticationFailureHandler extends SimpleUrlAuthenticationFailureHandler {

    /* 로그인 화면이 읽는 안내 코드 */
    public static final String CANCELLED = "oauth_cancelled";
    public static final String FAILED = "oauth_failed";

    private static final int LOGGED_CODE_MAX_LENGTH = 64;

    private final String cancelledUrl;
    private final String failedUrl;

    public OAuth2AuthenticationFailureHandler(
            @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") final String authUiUrl) {
        this.cancelledUrl = loginScreenUrl(authUiUrl, CANCELLED);
        this.failedUrl = loginScreenUrl(authUiUrl, FAILED);
    }

    private static String loginScreenUrl(final String authUiUrl, final String code) {
        return UriComponentsBuilder.fromHttpUrl(authUiUrl)
                .queryParam(DisabledOAuthProviderFilter.ERROR_PARAM, code)
                .build().toUriString();
    }

    @Override
    public void onAuthenticationFailure(final HttpServletRequest request,
                                        final HttpServletResponse response,
                                        final AuthenticationException exception) throws IOException {
        String errorCode = exception instanceof OAuth2AuthenticationException oauth && oauth.getError() != null
                ? oauth.getError().getErrorCode() : null;
        boolean cancelled = OAuth2ErrorCodes.ACCESS_DENIED.equals(errorCode);
        Throwable cause = exception.getCause();

        log.warn("[OAuth2AuthenticationFailureHandler] OAuth2 로그인 실패 - type: {}, errorCode: {}, cause: {}, result: {}",
                exception.getClass().getSimpleName(), loggable(errorCode),
                cause == null ? "-" : cause.getClass().getSimpleName(), cancelled ? CANCELLED : FAILED);

        getRedirectStrategy().sendRedirect(request, response, cancelled ? cancelledUrl : failedUrl);
    }

    /* 오류 코드는 소셜 쪽 응답이나 콜백 주소에서 올 수 있다. 코드에 쓰이는 글자만, 정해진 길이까지만 로그에 남긴다 */
    static String loggable(final String errorCode) {
        if (errorCode == null || errorCode.isEmpty()) {
            return "-";
        }
        String cleaned = errorCode.replaceAll("[^A-Za-z0-9_.-]", "?");
        return cleaned.length() > LOGGED_CODE_MAX_LENGTH ? cleaned.substring(0, LOGGED_CODE_MAX_LENGTH) : cleaned;
    }
}
