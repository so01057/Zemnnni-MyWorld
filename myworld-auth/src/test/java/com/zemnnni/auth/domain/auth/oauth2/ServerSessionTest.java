package com.zemnnni.auth.domain.auth.oauth2;

import com.sun.net.httpserver.HttpServer;
import com.zemnnni.auth.domain.auth.controller.AuthController;
import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.service.AuthService;
import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.user.controller.UserController;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserService;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.config.ErrorPageConfig;
import com.zemnnni.auth.global.config.SecurityConfig;
import com.zemnnni.common.constants.AuthConstants;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.boot.autoconfigure.data.redis.RedisAutoConfiguration;
import org.springframework.boot.autoconfigure.data.redis.RedisRepositoriesAutoConfiguration;
import org.springframework.boot.autoconfigure.flyway.FlywayAutoConfiguration;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;
import org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.SpringBootTest.WebEnvironment;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.security.oauth2.client.registration.ClientRegistration;
import org.springframework.security.oauth2.core.AuthorizationGrantType;
import org.springframework.security.oauth2.core.ClientAuthenticationMethod;

import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : ServerSessionTest
 * @작성일 : 2026-12-26
 * @설명 : auth는 서버 세션(JSESSIONID)을 소셜 로그인을 시작할 때만 만든다. 실제 필터 체인과 내장 서버에서 로그인·갱신·보통 API의
 *         응답을 보고, 이 PC에 띄운 지어낸 소셜 서버로 시작부터 콜백까지 확인한다(T-89)
 */
@SpringBootTest(classes = ServerSessionTest.SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT, properties = {
        "oauth2.auth-ui-url=" + ServerSessionTest.LOGIN_SCREEN})
class ServerSessionTest {

    static final String LOGIN_SCREEN = "https://auth-ui.example.test";
    private static final String SESSION_COOKIE = "JSESSIONID";
    private static final String USER_ID = "01hqt89user000000000000000";
    private static final String EMAIL = "t89@example.com";

    private static HttpServer socialServer;
    private static volatile String socialUser;

    @SpringBootConfiguration
    @EnableAutoConfiguration(exclude = {
            DataSourceAutoConfiguration.class, HibernateJpaAutoConfiguration.class, FlywayAutoConfiguration.class,
            RedisAutoConfiguration.class, RedisRepositoriesAutoConfiguration.class})
    @Import({SecurityConfig.class, ErrorPageConfig.class, AuthController.class, UserController.class, AuthCookieWriter.class,
            CustomOAuth2UserService.class, OAuthPendingStore.class, OAuth2AuthenticationSuccessHandler.class,
            OAuth2AuthenticationFailureHandler.class})
    static class SlimAuthApp {

        @Bean
        OAuthProviderRegistry providerRegistry() {
            String base = "http://localhost:" + socialServer.getAddress().getPort();
            return new OAuthProviderRegistry(List.of(ClientRegistration.withRegistrationId("kakao")
                    .clientId("id-for-test").clientSecret("test")
                    .clientAuthenticationMethod(ClientAuthenticationMethod.CLIENT_SECRET_POST)
                    .authorizationGrantType(AuthorizationGrantType.AUTHORIZATION_CODE)
                    .redirectUri("http://localhost/login/oauth2/code/kakao")
                    .authorizationUri(base + "/authorize").tokenUri(base + "/token").userInfoUri(base + "/me")
                    .userNameAttributeName("id")
                    .build()));
        }
    }

    @MockBean private AuthService authService;
    @MockBean private UserService userService;
    @MockBean private UserWithdrawalService userWithdrawalService;
    @MockBean private RefreshTokenService refreshTokenService;
    @MockBean private UserRepository userRepository;
    @MockBean private UserOauthRepository userOauthRepository;

    @LocalServerPort
    private int port;

    private final HttpClient client = HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NEVER).build();

    @BeforeAll
    static void startSocialServer() throws IOException {
        socialServer = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        answer("/token", () -> "{\"access_token\":\"made-up\",\"token_type\":\"bearer\",\"expires_in\":60}");
        answer("/me", () -> socialUser);
        socialServer.start();
    }

    private static void answer(final String path, final java.util.function.Supplier<String> body) {
        socialServer.createContext(path, exchange -> {
            exchange.getRequestBody().readAllBytes();
            byte[] bytes = body.get().getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, bytes.length);
            exchange.getResponseBody().write(bytes);
            exchange.close();
        });
    }

    @AfterAll
    static void stopSocialServer() {
        socialServer.stop(0);
    }

    @BeforeEach
    void setUp() {
        AuthService.AuthTokens tokens = new AuthService.AuthTokens(new LoginResponse("access", null, null), "refresh");
        given(authService.login(any())).willReturn(tokens);
        given(authService.refresh(any())).willReturn(tokens);
        given(refreshTokenService.getExpiryDays()).willReturn(30);
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(any())).willReturn(List.of());
    }

    private HttpResponse<String> send(final String method, final String path, final String body, final String... headers) throws Exception {
        HttpRequest.Builder request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path))
                .header("Accept", "application/json").header("Content-Type", "application/json")
                .method(method, body == null ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(body));
        if (headers.length > 0) {
            request.headers(headers);
        }
        return client.send(request.build(), HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
    }

    private static void assertNoSession(final HttpResponse<String> response, final int status) {
        assertThat(response.statusCode()).isEqualTo(status);
        assertThat(response.headers().allValues("Set-Cookie")).noneMatch(cookie -> cookie.startsWith(SESSION_COOKIE));
    }

    @Test
    @DisplayName("로그인·갱신·로그아웃·보통 API의 응답에 JSESSIONID가 없다")
    void ordinaryResponsesHaveNoSessionCookie() throws Exception {
        String[] user = {AuthConstants.HEADER_USER_ID, USER_ID, AuthConstants.HEADER_USER_ROLE, "USER"};

        HttpResponse<String> login = send("POST", "/api/v1/auth/login", "{\"loginId\":\"t89\",\"password\":\"made-up\"}");
        assertNoSession(login, 200);
        assertThat(login.headers().allValues("Set-Cookie")).anyMatch(cookie -> cookie.startsWith("refreshToken="));
        assertNoSession(send("POST", "/api/v1/auth/silent", null, "Cookie", "refreshToken=made-up"), 200);
        assertNoSession(send("GET", "/api/v1/users/" + USER_ID, null, user), 200);
        assertNoSession(send("POST", "/api/v1/auth/logout", null, user), 200);
        assertNoSession(send("GET", "/api/v1/users/check-exists?loginId=t89", null), 200);
    }

    /* 소셜 로그인을 시작하고, 소셜 쪽에서 돌아온 콜백의 응답을 돌려준다 */
    private HttpResponse<String> socialLogin() throws Exception {
        HttpResponse<String> start = send("GET", "/oauth2/authorization/kakao", null);
        assertThat(start.statusCode()).isEqualTo(302);
        String session = start.headers().allValues("Set-Cookie").stream()
                .filter(cookie -> cookie.startsWith(SESSION_COOKIE)).findFirst().orElseThrow().split(";", 2)[0];
        String location = start.headers().firstValue("Location").orElseThrow();
        String state = location.substring(location.indexOf("state=") + "state=".length()).split("&", 2)[0];
        return send("GET", "/login/oauth2/code/kakao?code=made-up&state=" + state, null, "Cookie", session);
    }

    private static String kakaoUser(final String id, final String email, final String nickname) {
        return "{\"id\":" + id + ",\"kakao_account\":{\"email\":\"" + email + "\",\"is_email_valid\":true,\"is_email_verified\":true,"
                + "\"profile\":{\"nickname\":\"" + nickname + "\"}}}";
    }

    private static void assertSentToLogin(final HttpResponse<String> response, final String status) {
        assertThat(response.statusCode()).isEqualTo(302);
        assertThat(response.headers().firstValue("Location").orElseThrow())
                .startsWith(LOGIN_SCREEN + "?oauth_pending=").endsWith("&status=" + status);
        assertThat(response.headers().allValues("Set-Cookie")).anyMatch(cookie -> cookie.startsWith("oauthPending="));
    }

    @Test
    @DisplayName("소셜 로그인은 시작할 때만 세션을 만들고, 콜백은 대기 정보와 함께 로그인 화면으로 간다")
    void socialLoginStillWorks() throws Exception {
        socialUser = kakaoUser("89", EMAIL, "홍길동");

        HttpResponse<String> callback = socialLogin();

        assertSentToLogin(callback, "new");
        verify(userRepository).findAllByNormalizedEmail(EMAIL);
    }

    @Test
    @DisplayName("소셜 로그인에 쓴 세션으로는 로그인한 것이 되지 않고, 그 뒤 보통 API의 응답은 JSESSIONID를 새로 내리지 않는다")
    void socialSessionIsNotALogin() throws Exception {
        socialUser = kakaoUser("89", EMAIL, "홍길동");
        String[] cookies = socialLogin().headers().allValues("Set-Cookie").stream()
                .filter(cookie -> cookie.startsWith(SESSION_COOKIE)).map(cookie -> cookie.split(";", 2)[0]).toArray(String[]::new);
        assertThat(cookies).hasSize(1);

        int anonymous = send("GET", "/api/v1/users/" + USER_ID, null).statusCode();
        assertThat(anonymous).isEqualTo(403);
        assertNoSession(send("GET", "/api/v1/users/" + USER_ID, null, "Cookie", cookies[0]), anonymous);
        assertNoSession(send("GET", "/api/v1/users/" + USER_ID, null, "Cookie", cookies[0],
                AuthConstants.HEADER_USER_ID, USER_ID, AuthConstants.HEADER_USER_ROLE, "USER"), 200);
        assertNoSession(send("POST", "/api/v1/auth/silent", null, "Cookie", cookies[0] + "; refreshToken=made-up"), 200);
    }

    @Test
    @DisplayName("소셜이 준 값의 글자를 검사함: 콜백은 500이 아니라 로그인 화면으로 간다")
    void socialValuesAreCheckedInCallback() throws Exception {
        String nul = "\\u0000";
        socialUser = kakaoUser("89", "t89" + nul + "@example.com", "홍길동");
        assertSentToLogin(socialLogin(), "email_in_use");
        verify(userRepository, never()).findAllByNormalizedEmail(any());

        socialUser = kakaoUser("89", EMAIL, "홍" + nul + "길동");
        assertSentToLogin(socialLogin(), "new");

        socialUser = kakaoUser("\"8" + nul + "9\"", EMAIL, "홍길동");
        HttpResponse<String> failed = socialLogin();
        assertThat(failed.statusCode()).isEqualTo(302);
        assertThat(failed.headers().firstValue("Location")).contains(LOGIN_SCREEN + "?error=oauth_failed");
    }
}
