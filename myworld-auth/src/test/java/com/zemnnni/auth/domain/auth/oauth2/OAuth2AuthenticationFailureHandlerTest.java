package com.zemnnni.auth.domain.auth.oauth2;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.authentication.BadCredentialsException;
import org.springframework.security.core.AuthenticationException;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.OAuth2Error;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuth2AuthenticationFailureHandlerTest
 * @작성일 : 2026-12-25
 * @설명 : 소셜 로그인 실패는 정해진 코드(oauth_cancelled, oauth_failed)만 실어 로그인 화면으로 보내고,
 *         예외 문구는 주소에도 로그에도 남기지 않는다(T-82b)
 */
@ExtendWith(OutputCaptureExtension.class)
class OAuth2AuthenticationFailureHandlerTest {

    private static final String LOGIN_SCREEN = "https://auth-ui.example.test";
    private static final String DETAIL = "made-up detail with uid 5544332211";

    private final OAuth2AuthenticationFailureHandler handler = new OAuth2AuthenticationFailureHandler(LOGIN_SCREEN);

    private String redirectFor(final AuthenticationException exception) throws Exception {
        MockHttpServletResponse response = new MockHttpServletResponse();
        handler.onAuthenticationFailure(new MockHttpServletRequest(), response, exception);
        assertThat(response.getStatus()).isEqualTo(302);
        return response.getRedirectedUrl();
    }

    @Test
    @DisplayName("소셜 쪽에서 취소(access_denied)하면 oauth_cancelled, 주소에 예외 문구가 없다")
    void cancelled() throws Exception {
        String url = redirectFor(new OAuth2AuthenticationException(new OAuth2Error("access_denied", DETAIL, null), DETAIL));

        assertThat(url).isEqualTo(LOGIN_SCREEN + "?error=oauth_cancelled");
    }

    @Test
    @DisplayName("그 밖의 OAuth2 오류와 다른 인증 예외는 모두 oauth_failed, 주소에 예외 문구가 없다")
    void failed() throws Exception {
        assertThat(redirectFor(new OAuth2AuthenticationException(new OAuth2Error("invalid_user_info_response", DETAIL, null), DETAIL)))
                .isEqualTo(LOGIN_SCREEN + "?error=oauth_failed");
        assertThat(redirectFor(new OAuth2AuthenticationException(DETAIL))).isEqualTo(LOGIN_SCREEN + "?error=oauth_failed");
        assertThat(redirectFor(new BadCredentialsException(DETAIL))).isEqualTo(LOGIN_SCREEN + "?error=oauth_failed");
    }

    @Test
    @DisplayName("로그에는 예외 종류와 오류 코드만 남고 예외 문구는 없다. 오류 코드의 다른 글자는 가리고 길이를 자른다")
    void logsTypeAndCodeOnly(final CapturedOutput output) throws Exception {
        redirectFor(new OAuth2AuthenticationException(new OAuth2Error("server_error", DETAIL, null), DETAIL,
                new IllegalStateException(DETAIL)));
        redirectFor(new OAuth2AuthenticationException(new OAuth2Error("bad\ncode <x>", DETAIL, null), DETAIL));

        assertThat(output.getAll())
                .contains("[OAuth2AuthenticationFailureHandler] OAuth2 로그인 실패 - type: OAuth2AuthenticationException, "
                        + "errorCode: server_error, cause: IllegalStateException, result: oauth_failed")
                .contains("errorCode: bad?code??x?, cause: -")
                .doesNotContain(DETAIL, "5544332211");
        assertThat(OAuth2AuthenticationFailureHandler.loggable("a".repeat(200))).hasSize(64);
        assertThat(OAuth2AuthenticationFailureHandler.loggable(null)).isEqualTo("-");
    }
}
