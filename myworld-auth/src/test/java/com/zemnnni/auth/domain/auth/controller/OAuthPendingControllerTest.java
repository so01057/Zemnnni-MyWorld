package com.zemnnni.auth.domain.auth.controller;

import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.oauth2.OAuth2AuthenticationSuccessHandler;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.service.OAuthPendingService;
import com.zemnnni.auth.domain.auth.service.OAuthPendingService.OAuthLoginResult;
import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ExceptionHandlingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import jakarta.servlet.http.Cookie;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Import;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.authentication.TestingAuthenticationToken;
import org.springframework.security.oauth2.core.user.DefaultOAuth2User;
import org.springframework.test.web.servlet.MockMvc;

import java.util.Collections;
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.BDDMockito.given;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingControllerTest
 * @작성일 : 2026-12-24
 * @설명 : 소셜 로그인 확인 경로가 콜백이 내린 쿠키를 서비스에 넘기는지, 쿠키가 없으면 없는 토큰과 같은 410인지,
 *         쓰고 나면 쿠키를 지우는지, 콜백이 내리는 쿠키의 속성과 로그에 토큰이 없는지 (T-66a)
 */
@WebMvcTest(OAuthPendingController.class)
@AutoConfigureMockMvc(addFilters = false)
@Import(AuthCookieWriter.class)
@ImportAutoConfiguration(ExceptionHandlingAutoConfiguration.class)
@ExtendWith(OutputCaptureExtension.class)
class OAuthPendingControllerTest {

    private static final String COOKIE = AuthCookieWriter.OAUTH_PENDING_COOKIE_NAME;

    @Autowired
    private MockMvc mockMvc;

    @Autowired
    private AuthCookieWriter cookieWriter;

    @MockBean
    private OAuthPendingService oauthPendingService;

    @MockBean
    private RefreshTokenService refreshTokenService;

    private static OAuthLoginResult loginResult() {
        return new OAuthLoginResult("access-raw", "refresh-raw", new LoginResponse("access-raw", null, null));
    }

    private static ZemnnniException expired() {
        return new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
    }

    @Test
    @DisplayName("조회·확인·가입은 쿠키 값을 서비스에 넘긴다")
    void passesCookieToService() throws Exception {
        given(oauthPendingService.getPending("t1", "key-1")).willReturn(new OAuthPendingResponse("new", "KAKAO", "h***@example.com", "홍길동"));
        given(oauthPendingService.confirm("t1", "key-1")).willReturn(loginResult());
        given(oauthPendingService.register(any(), eq("key-1"))).willReturn(loginResult());

        mockMvc.perform(get("/api/v1/auth/oauth/pending/t1").cookie(new Cookie(COOKIE, "key-1")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.status").value("new"));
        mockMvc.perform(post("/api/v1/auth/oauth/confirm/t1").cookie(new Cookie(COOKIE, "key-1")))
                .andExpect(status().isOk());
        mockMvc.perform(post("/api/v1/auth/oauth/register").cookie(new Cookie(COOKIE, "key-1"))
                        .contentType(MediaType.APPLICATION_JSON).content("{\"token\":\"t1\",\"nickname\":\"홍길동\"}"))
                .andExpect(status().isOk());
    }

    @Test
    @DisplayName("쿠키가 없으면 세 경로 모두 없는 토큰과 같은 410 AUTH018이다")
    void withoutCookieIsGone() throws Exception {
        given(oauthPendingService.getPending(eq("t1"), isNull())).willThrow(expired());
        given(oauthPendingService.confirm(eq("t1"), isNull())).willThrow(expired());
        given(oauthPendingService.register(any(), isNull())).willThrow(expired());

        mockMvc.perform(get("/api/v1/auth/oauth/pending/t1"))
                .andExpect(status().isGone()).andExpect(jsonPath("$.code").value("AUTH018"));
        mockMvc.perform(post("/api/v1/auth/oauth/confirm/t1"))
                .andExpect(status().isGone()).andExpect(jsonPath("$.code").value("AUTH018"));
        mockMvc.perform(post("/api/v1/auth/oauth/register")
                        .contentType(MediaType.APPLICATION_JSON).content("{\"token\":\"t1\",\"nickname\":\"홍길동\"}"))
                .andExpect(status().isGone()).andExpect(jsonPath("$.code").value("AUTH018"));
    }

    @Test
    @DisplayName("같은 이메일의 기존 계정이 있으면 409 AUTH044와 안내 문구를 준다(어떤 방법으로 가입됐는지는 알리지 않는다)")
    void emailInUseMessage() throws Exception {
        given(oauthPendingService.getPending("t1", "key-1")).willThrow(new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE));

        mockMvc.perform(get("/api/v1/auth/oauth/pending/t1").cookie(new Cookie(COOKIE, "key-1")))
                .andExpect(status().isConflict())
                .andExpect(jsonPath("$.code").value("AUTH044"))
                .andExpect(jsonPath("$.detail").value("이미 가입된 이메일입니다. 처음 가입한 방법으로 로그인해 주세요."));
    }

    @Test
    @DisplayName("확인이 끝나면 refresh 쿠키를 내리고 대기 쿠키를 지운다. 실패하면 쿠키를 건드리지 않는다")
    void clearsPendingCookieAfterUse() throws Exception {
        given(oauthPendingService.confirm("t1", "key-1")).willReturn(loginResult());
        given(oauthPendingService.confirm("t2", "key-1")).willThrow(expired());

        List<String> setCookies = mockMvc.perform(post("/api/v1/auth/oauth/confirm/t1").cookie(new Cookie(COOKIE, "key-1")))
                .andExpect(status().isOk())
                .andReturn().getResponse().getHeaders(HttpHeaders.SET_COOKIE);

        assertThat(setCookies).anySatisfy(c -> assertThat(c).startsWith("refreshToken=refresh-raw;"));
        assertThat(setCookies).anySatisfy(c -> assertThat(c)
                .startsWith(COOKIE + "=;")
                .contains("Path=/api/v1/auth/oauth").contains("Max-Age=0").contains("Secure").contains("HttpOnly").contains("SameSite=Strict"));

        assertThat(mockMvc.perform(post("/api/v1/auth/oauth/confirm/t2").cookie(new Cookie(COOKIE, "key-1")))
                .andExpect(status().isGone())
                .andReturn().getResponse().getHeaders(HttpHeaders.SET_COOKIE)).isEmpty();
    }

    @Test
    @DisplayName("콜백 성공: 대기 정보를 브라우저에 묶는 쿠키(HttpOnly, Secure, 좁은 경로, 10분)를 내리고 토큰을 로그에 남기지 않는다")
    void successHandlerBindsBrowser(final CapturedOutput output) throws Exception {
        OAuthPendingStore store = new OAuthPendingStore();
        String token = store.save(store.buildNew("KAKAO", "uid-1", "hong@example.com", true, "홍길동"));
        OAuth2AuthenticationSuccessHandler handler = new OAuth2AuthenticationSuccessHandler(store, cookieWriter, "http://localhost:5174");
        MockHttpServletResponse response = new MockHttpServletResponse();

        handler.onAuthenticationSuccess(new MockHttpServletRequest(), response, new TestingAuthenticationToken(
                new DefaultOAuth2User(Collections.emptyList(), Map.of("pendingToken", token), "pendingToken"), null));

        String setCookie = response.getHeader(HttpHeaders.SET_COOKIE);
        assertThat(setCookie).startsWith(COOKIE + "=")
                .contains("Path=/api/v1/auth/oauth").contains("Max-Age=600").contains("Secure").contains("HttpOnly").contains("SameSite=Strict")
                .doesNotContain("Domain=");
        String browserKey = setCookie.substring((COOKIE + "=").length(), setCookie.indexOf(';'));
        assertThat(browserKey).isNotEqualTo(token);
        assertThat(store.get(token, browserKey)).isNotNull();
        assertThat(response.getRedirectedUrl()).isEqualTo("http://localhost:5174?oauth_pending=" + token + "&status=new");
        assertThat(output.getAll()).contains("pending 리다이렉트").doesNotContain(token).doesNotContain(browserKey);
    }

    @Test
    @DisplayName("콜백 성공인데 대기 정보가 없으면 쿠키를 내리지 않고 status=error로 보낸다")
    void successHandlerWithoutPending() throws Exception {
        OAuth2AuthenticationSuccessHandler handler = new OAuth2AuthenticationSuccessHandler(new OAuthPendingStore(), cookieWriter, "http://localhost:5174");
        MockHttpServletResponse response = new MockHttpServletResponse();

        handler.onAuthenticationSuccess(new MockHttpServletRequest(), response, new TestingAuthenticationToken(
                new DefaultOAuth2User(Collections.emptyList(), Map.of("pendingToken", "gone"), "pendingToken"), null));

        assertThat(response.getHeader(HttpHeaders.SET_COOKIE)).isNull();
        assertThat(response.getRedirectedUrl()).endsWith("status=error");
    }
}
