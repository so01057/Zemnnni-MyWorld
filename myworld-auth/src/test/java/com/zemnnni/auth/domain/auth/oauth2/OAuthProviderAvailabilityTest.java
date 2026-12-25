package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.auth.controller.OAuthProviderController;
import com.zemnnni.auth.global.config.ErrorPageConfig;
import com.zemnnni.auth.global.config.OAuth2Config;
import com.zemnnni.auth.global.config.SecurityConfig;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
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
import org.springframework.context.annotation.Import;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthProviderAvailabilityTest
 * @작성일 : 2026-12-25
 * @설명 : 소셜 로그인 제공자가 0개·1개·2개 켜진 설정에서, 켜진 제공자 목록과 소셜 로그인 시작 요청의 응답을
 *         실제 필터 체인과 내장 서버로 확인한다. 꺼졌거나 모르는 제공자는 500이 아니라 로그인 화면으로 돌아가고,
 *         브라우저에는 Spring Boot의 기본 오류 화면이 보이지 않는다(T-84a)
 */
class OAuthProviderAvailabilityTest {

    private static final String LOGIN_SCREEN = "https://auth-ui.example.test";
    private static final String FAILURE_SCREEN = "https://login-failure.example.test/login";
    private static final String UNAVAILABLE = LOGIN_SCREEN + "?error=oauth_provider_unavailable";
    private static final String HTML = "text/html";
    private static final String JSON = "application/json";

    /* 값은 지어낸 것이고, 응답에 새지 않는지 볼 때도 쓴다 */
    private static final String GOOGLE_ID = "google-id-for-test";
    private static final String KAKAO_ID = "kakao-id-for-test";

    @SpringBootConfiguration
    @EnableAutoConfiguration(exclude = {
            DataSourceAutoConfiguration.class, HibernateJpaAutoConfiguration.class, FlywayAutoConfiguration.class,
            RedisAutoConfiguration.class, RedisRepositoriesAutoConfiguration.class})
    @Import({SecurityConfig.class, OAuth2Config.class, ErrorPageConfig.class, OAuthProviderController.class,
            OAuth2AuthenticationFailureHandler.class})
    static class SlimAuthApp {

        @MockBean
        CustomOAuth2UserService customOAuth2UserService;

        @MockBean
        OAuth2AuthenticationSuccessHandler successHandler;
    }

    abstract static class Scenario {

        private final HttpClient client = HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NEVER).build();

        @LocalServerPort
        int port;

        HttpResponse<String> get(final String path, final String accept) throws Exception {
            HttpRequest request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path))
                    .header("Accept", accept)
                    .GET()
                    .build();
            return client.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        }

        String providers() throws Exception {
            HttpResponse<String> response = get(OAuthProviderController.PATH, JSON);
            assertThat(response.statusCode()).isEqualTo(200);
            assertThat(response.body()).doesNotContain(GOOGLE_ID, KAKAO_ID, "client", "secret");
            return response.body();
        }

        void assertSentBackToLogin(final String provider) throws Exception {
            HttpResponse<String> response = get("/oauth2/authorization/" + provider, HTML);
            assertThat(response.statusCode()).isEqualTo(302);
            assertThat(response.headers().firstValue("Location")).contains(UNAVAILABLE);
        }

        void assertSentToProvider(final String provider, final String providerHost, final String clientId) throws Exception {
            HttpResponse<String> response = get("/oauth2/authorization/" + provider, HTML);
            assertThat(response.statusCode()).isEqualTo(302);
            String location = response.headers().firstValue("Location").orElseThrow();
            assertThat(location).startsWith("https://" + providerHost + "/").contains("client_id=" + clientId);
        }
    }

    @Nested
    @DisplayName("켜진 제공자가 없을 때")
    @SpringBootTest(classes = SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT, properties = {
            "oauth2.auth-ui-url=" + LOGIN_SCREEN, "oauth2.failure-redirect-url=" + FAILURE_SCREEN})
    class NoProvider extends Scenario {

        @Test
        @DisplayName("목록은 비어 있다")
        void listIsEmpty() throws Exception {
            assertThat(providers()).contains("\"data\":[]");
        }

        @Test
        @DisplayName("어느 제공자로 시작해도 500이 아니라 안내 코드와 함께 로그인 화면으로 돌아간다")
        void everyProviderGoesBackToLogin() throws Exception {
            assertSentBackToLogin("kakao");
            assertSentBackToLogin("google");
            assertSentBackToLogin("naver");
        }

        @Test
        @DisplayName("요청에 든 제공자 이름은 돌아가는 주소에 실리지 않는다")
        void providerNameIsNotReflected() throws Exception {
            HttpResponse<String> response = get("/oauth2/authorization/%3Cscript%3E", HTML);

            assertThat(response.statusCode()).isEqualTo(302);
            assertThat(response.headers().firstValue("Location")).contains(UNAVAILABLE);
        }

        @Test
        @DisplayName("콜백 주소를 직접 열어도 500이 아니라 실패 화면으로 돌아간다")
        void callbackGoesToFailureScreen() throws Exception {
            HttpResponse<String> response = get("/login/oauth2/code/kakao?code=c&state=s", HTML);

            assertThat(response.statusCode()).isEqualTo(302);
            assertThat(response.headers().firstValue("Location").orElseThrow()).startsWith(FAILURE_SCREEN + "?error=");
        }

        @Test
        @DisplayName("필터에서 거절된 요청을 브라우저로 열면 기본 오류 화면 대신 짧은 안내가 보인다")
        void browserSeesGuideInsteadOfWhitelabel() throws Exception {
            /* 주소의 세미콜론은 Spring Security 방화벽이 400으로 거절한다(컨트롤러 밖의 오류) */
            HttpResponse<String> response = get("/oauth2/providers;v=1", HTML);

            assertThat(response.statusCode()).isEqualTo(400);
            assertThat(response.headers().firstValue("Content-Type").orElseThrow()).startsWith(HTML);
            assertThat(response.body())
                    .contains("요청을 처리할 수 없어요", "href=\"" + LOGIN_SCREEN + "\"")
                    .doesNotContain("Whitelabel", "v=1");
        }

        @Test
        @DisplayName("같은 요청을 JSON으로 받으면 지금처럼 JSON 오류다")
        void apiStillGetsJsonError() throws Exception {
            HttpResponse<String> response = get("/oauth2/providers;v=1", JSON);

            assertThat(response.statusCode()).isEqualTo(400);
            assertThat(response.headers().firstValue("Content-Type").orElseThrow()).startsWith(JSON);
            assertThat(response.body()).contains("\"status\":400");
        }
    }

    @Nested
    @DisplayName("카카오만 켜져 있을 때")
    @SpringBootTest(classes = SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT, properties = {
            "oauth2.auth-ui-url=" + LOGIN_SCREEN, "oauth2.failure-redirect-url=" + FAILURE_SCREEN,
            "oauth2.kakao.client-id=" + KAKAO_ID, "oauth2.kakao.client-secret=test"})
    class OneProvider extends Scenario {

        @Test
        @DisplayName("목록에는 카카오만 있다")
        void listHasKakaoOnly() throws Exception {
            assertThat(providers()).contains("\"data\":[\"kakao\"]");
        }

        @Test
        @DisplayName("카카오로 시작하면 카카오로 넘어간다")
        void kakaoStarts() throws Exception {
            assertSentToProvider("kakao", "kauth.kakao.com", KAKAO_ID);
        }

        @Test
        @DisplayName("꺼진 구글과 모르는 제공자는 로그인 화면으로 돌아간다")
        void othersGoBackToLogin() throws Exception {
            assertSentBackToLogin("google");
            assertSentBackToLogin("naver");
            assertSentBackToLogin("KAKAO");
        }

        @Test
        @DisplayName("id만 있고 secret이 없는 제공자는 꺼진 것이다")
        void listIgnoresHalfConfigured() throws Exception {
            assertThat(providers()).doesNotContain("google");
        }
    }

    @Nested
    @DisplayName("구글과 카카오가 켜져 있을 때")
    @SpringBootTest(classes = SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT, properties = {
            "oauth2.auth-ui-url=" + LOGIN_SCREEN, "oauth2.failure-redirect-url=" + FAILURE_SCREEN,
            "oauth2.google.client-id=" + GOOGLE_ID, "oauth2.google.client-secret=test",
            "oauth2.kakao.client-id=" + KAKAO_ID, "oauth2.kakao.client-secret=test"})
    class TwoProviders extends Scenario {

        @Test
        @DisplayName("목록에는 둘 다 있다")
        void listHasBoth() throws Exception {
            assertThat(providers()).contains("\"data\":[\"google\",\"kakao\"]");
        }

        @Test
        @DisplayName("둘 다 제공자로 넘어간다")
        void bothStart() throws Exception {
            assertSentToProvider("google", "accounts.google.com", GOOGLE_ID);
            assertSentToProvider("kakao", "kauth.kakao.com", KAKAO_ID);
        }

        @Test
        @DisplayName("모르는 제공자는 로그인 화면으로 돌아간다")
        void unknownGoesBackToLogin() throws Exception {
            assertSentBackToLogin("naver");
        }
    }
}
