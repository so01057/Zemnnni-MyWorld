package com.zemnnni.auth.domain.auth.oauth2;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.auth.controller.OAuthProviderController;
import com.zemnnni.auth.global.config.ErrorPageConfig;
import com.zemnnni.auth.global.config.OAuth2Config;
import com.zemnnni.auth.global.config.SecurityConfig;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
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
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Import;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthProviderAvailabilityTest
 * @작성일 : 2026-12-25
 * @설명 : 소셜 로그인 제공자가 0개·1개·2개 켜진 설정에서, 켜진 제공자 목록과 소셜 로그인 시작 요청의 응답을
 *         실제 필터 체인과 내장 서버로 확인한다. 꺼졌거나 모르는 제공자는 500이 아니라 로그인 화면으로 돌아가고,
 *         브라우저에는 Spring Boot의 기본 오류 화면이 보이지 않는다(T-84a).
 *         소셜 로그인 실패는 정해진 코드만 실어 로그인 화면으로 가고, 오류 응답에는 서버 종류가 드러나지 않는다(T-82b)
 */
class OAuthProviderAvailabilityTest {

    private static final String LOGIN_SCREEN = "https://auth-ui.example.test";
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
            return send("GET", path, accept, null);
        }

        HttpResponse<String> send(final String method, final String path, final String accept, final String cookie) throws Exception {
            HttpRequest.Builder request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path))
                    .header("Accept", accept)
                    .method(method, HttpRequest.BodyPublishers.noBody());
            if (cookie != null) {
                request.header("Cookie", cookie);
            }
            return client.send(request.build(), HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        }

        /* 실패는 정해진 코드 하나만 실어 로그인 화면으로 보낸다. 주소에 다른 값이 붙지 않는다 */
        void assertSentToLoginWith(final HttpResponse<String> response, final String code) {
            assertThat(response.statusCode()).isEqualTo(302);
            assertThat(response.headers().firstValue("Location")).contains(LOGIN_SCREEN + "?error=" + code);
        }

        void assertErrorHeaders(final HttpResponse<String> response) {
            assertThat(response.headers().allValues("Cache-Control")).containsExactly("no-store");
            assertThat(response.headers().allValues("X-Content-Type-Options")).containsExactly("nosniff");
            assertThat(response.headers().firstValue("Server")).isEmpty();
        }

        void assertGuidePage(final HttpResponse<String> response, final int status) {
            assertThat(response.statusCode()).isEqualTo(status);
            assertThat(response.headers().firstValue("Content-Type").orElseThrow()).startsWith(HTML);
            assertThat(response.body())
                    .contains("요청을 처리할 수 없어요", "href=\"" + LOGIN_SCREEN + "\"")
                    .doesNotContain("Whitelabel", "Tomcat", "HTTP Status", "Apache");
            assertErrorHeaders(response);
        }

        void assertJsonError(final HttpResponse<String> response, final int status) {
            assertThat(response.statusCode()).isEqualTo(status);
            assertThat(response.headers().firstValue("Content-Type").orElseThrow()).startsWith(JSON);
            assertThat(response.body()).contains("\"status\":" + status).doesNotContain("Tomcat", "trace");
            assertErrorHeaders(response);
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
            "oauth2.auth-ui-url=" + LOGIN_SCREEN})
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
        @DisplayName("콜백 주소를 직접 열어도 500이 아니라 실패 코드와 함께 로그인 화면으로 돌아간다")
        void callbackGoesToLoginScreenWithCode() throws Exception {
            assertSentToLoginWith(get("/login/oauth2/code/kakao?code=c&state=s", HTML), "oauth_failed");
        }

        @Test
        @DisplayName("값 없는 콜백과 지어낸 오류 값이 든 콜백도 같은 코드로 로그인 화면에 가고, 주소에 예외 문구나 요청 값이 실리지 않는다")
        void callbackWithoutValuesCarriesOnlyTheCode() throws Exception {
            assertSentToLoginWith(get("/login/oauth2/code/kakao", HTML), "oauth_failed");
            assertSentToLoginWith(get("/login/oauth2/code/google", HTML), "oauth_failed");
            assertSentToLoginWith(
                    get("/login/oauth2/code/kakao?error=%3Cscript%3E&error_description=made-up-words&state=s", HTML), "oauth_failed");
        }

        @Test
        @DisplayName("꺼진 제공자로 시작하는 요청이 GET이 아니면 돌려보내지 않고 405다")
        void disabledProviderStartIsGetOnly() throws Exception {
            for (String method : new String[] {"POST", "PUT", "DELETE"}) {
                HttpResponse<String> response = send(method, "/oauth2/authorization/kakao", JSON, null);

                assertThat(response.statusCode()).as(method).isEqualTo(405);
                assertThat(response.headers().firstValue("Allow")).contains("GET");
                assertThat(response.headers().firstValue("Location")).isEmpty();
            }
        }

        @Test
        @DisplayName("필터에 들기 전에 거절된 요청(방화벽의 400)의 안내 응답에 Cache-Control: no-store와 X-Content-Type-Options: nosniff가 있다")
        void firewallRejectionCarriesNoStoreAndNosniff() throws Exception {
            assertGuidePage(get("/oauth2/providers;v=1", HTML), 400);
            assertJsonError(get("/oauth2/providers;v=1", JSON), 400);
        }

        @Test
        @DisplayName("/error를 직접 열면 기본 오류 화면이나 500이 아니라 404 안내(브라우저)와 404 JSON(API)이다")
        void errorPathOpenedDirectlyIsNotFound() throws Exception {
            assertGuidePage(get("/error", HTML), 404);
            assertJsonError(get("/error", JSON), 404);
            /* timestamp의 밀리초에는 어떤 숫자든 들 수 있어 빼고 본다 */
            Map<?, ?> body = new ObjectMapper().readValue(get("/error", JSON).body(), Map.class);
            body.remove("timestamp");
            assertThat(body.get("error")).isEqualTo("Not Found");
            assertThat(body.toString()).doesNotContain("999");
        }

        @Test
        @DisplayName("인코딩된 빗금이 든 주소처럼 Tomcat이 스스로 거절하는 400도 Tomcat 기본 화면이 아니라 같은 안내와 JSON이다")
        void containerRejectionShowsGuideInsteadOfTomcatPage() throws Exception {
            assertGuidePage(get("/oauth2/providers%2Fx", HTML), 400);
            assertJsonError(get("/oauth2/providers%2Fx", JSON), 400);
            assertThat(get("/oauth2/providers%2Fx", HTML).body()).doesNotContain("providers");
            /* /error를 거친 JSON에는 path가 있다. Tomcat이 스스로 답한 JSON에는 없다 */
            assertThat(get("/oauth2/providers%2Fx", JSON).body()).doesNotContain("path", "providers");
            assertThat(get("/oauth2/providers;v=1", JSON).body()).contains("\"path\"");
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
    @ExtendWith(OutputCaptureExtension.class)
    @SpringBootTest(classes = SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT, properties = {
            "oauth2.auth-ui-url=" + LOGIN_SCREEN,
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

        /* 소셜 로그인을 시작해 세션 쿠키와 state를 받는다(소셜 사이트로 넘어가기 직전의 브라우저 상태) */
        private String[] startKakaoLogin() throws Exception {
            HttpResponse<String> start = get("/oauth2/authorization/kakao", HTML);
            String cookie = start.headers().firstValue("Set-Cookie").orElseThrow().split(";", 2)[0];
            String location = start.headers().firstValue("Location").orElseThrow();
            String state = location.substring(location.indexOf("state=") + "state=".length()).split("&", 2)[0];
            return new String[] {cookie, state};
        }

        @Test
        @DisplayName("사용자가 소셜 쪽에서 취소하면 oauth_cancelled 코드로 로그인 화면에 간다")
        void cancelGoesToLoginScreenAsCancelled(final CapturedOutput output) throws Exception {
            String[] browser = startKakaoLogin();

            HttpResponse<String> response = send("GET", "/login/oauth2/code/kakao?error=access_denied"
                    + "&error_description=made-up-cancel-words&state=" + browser[1], HTML, browser[0]);

            assertSentToLoginWith(response, "oauth_cancelled");
            assertThat(output.getAll())
                    .contains("[OAuth2AuthenticationFailureHandler] OAuth2 로그인 실패", "errorCode: access_denied", "result: oauth_cancelled")
                    .doesNotContain("made-up-cancel-words", browser[1]);
        }

        @Test
        @DisplayName("그 밖의 실패는 oauth_failed 코드로 로그인 화면에 가고, 소셜 쪽이 준 문구는 주소에도 로그에도 없다")
        void failureGoesToLoginScreenAsFailed(final CapturedOutput output) throws Exception {
            String[] browser = startKakaoLogin();

            HttpResponse<String> response = send("GET", "/login/oauth2/code/kakao?error=server_error"
                    + "&error_description=made-up-failure-words&state=" + browser[1], HTML, browser[0]);

            assertSentToLoginWith(response, "oauth_failed");
            assertThat(output.getAll())
                    .contains("errorCode: server_error", "result: oauth_failed")
                    .doesNotContain("made-up-failure-words", browser[1]);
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
            "oauth2.auth-ui-url=" + LOGIN_SCREEN,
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
