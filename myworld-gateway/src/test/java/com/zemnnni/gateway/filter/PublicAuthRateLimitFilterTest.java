package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.slf4j.LoggerFactory;
import org.springframework.context.support.ResourceBundleMessageSource;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.publisher.Mono;

import java.time.Duration;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicLong;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : PublicAuthRateLimitFilterTest
 * @작성일 : 2026-12-26
 * @설명 : 공개 인증 경로의 묶음별 한도, 주소별로 따로 세기, 로그인한 요청과 서비스 API는 세지 않기, 429의 모양과 로그를 검증
 */
class PublicAuthRateLimitFilterTest {

    private static final String CLIENT = "192.0.2.10";
    private static final String OTHER_CLIENT = "192.0.2.11";

    private final AtomicLong now = new AtomicLong();
    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();
    private PublicAuthRateLimitFilter filter;

    @BeforeEach
    void setUp() {
        ResourceBundleMessageSource messages = new ResourceBundleMessageSource();
        messages.setBasenames("gateway-messages");
        messages.setDefaultEncoding("UTF-8");
        filter = new PublicAuthRateLimitFilter(new AuthRateLimitProperties(10, 120, 30, 120, 1000), new GatewayProblemWriter(messages), now::get);
        logs.start();
        logger().addAppender(logs);
    }

    @AfterEach
    void detachLogs() {
        logger().detachAppender(logs);
    }

    @ParameterizedTest
    @CsvSource({
            "POST, /api/v1/auth/login, 10",
            "POST, /api/v1/users, 10",
            "POST, /api/v1/auth/silent, 120",
            "GET, /api/v1/auth/oauth/pending/abc, 30",
            "POST, /api/v1/auth/oauth/confirm/abc, 30",
            "POST, /api/v1/auth/oauth/register, 30",
            "GET, /api/v1/users/check-exists, 30",
            "POST, /api/v1/auth/logout, 120",
            "GET, /api/v1/portal/services, 120",
            "GET, /oauth2/providers, 120",
            "GET, /login/oauth2/code/google, 120",
            "GET, /api/v1/users/42/icon/manifest, 120",
            "OPTIONS, /api/v1/auth/login, 120"})
    @DisplayName("묶음마다 정한 한도까지 지나가고 그다음은 429다. 다른 주소는 영향을 받지 않는다")
    void limitsEachGroup(final String method, final String path, final int limit) {
        for (int i = 0; i < limit; i++) {
            assertThat(status(method, path, CLIENT)).as("요청 %d", i + 1).isNull();
        }

        assertThat(status(method, path, CLIENT)).isEqualTo(HttpStatus.TOO_MANY_REQUESTS);
        assertThat(status(method, path, OTHER_CLIENT)).isNull();
        now.addAndGet(Duration.ofMinutes(1).toNanos());
        assertThat(status(method, path, CLIENT)).isNull();
    }

    @Test
    @DisplayName("로그인과 가입은 한 묶음으로 세고, 다른 묶음은 따로 센다")
    void sharesLimitInsideGroupOnly() {
        for (int i = 0; i < 5; i++) {
            status("POST", "/api/v1/auth/login", CLIENT);
            status("POST", "/api/v1/users", CLIENT);
        }

        assertThat(status("POST", "/api/v1/auth/login", CLIENT)).isEqualTo(HttpStatus.TOO_MANY_REQUESTS);
        assertThat(status("POST", "/api/v1/users", CLIENT)).isEqualTo(HttpStatus.TOO_MANY_REQUESTS);
        assertThat(status("POST", "/api/v1/auth/silent", CLIENT)).isNull();
    }

    @ParameterizedTest
    @ValueSource(strings = {"/health", "/auth/health", "/api/v1/plan/events", "/api/v1/blog/posts", "/api/v1/tech-stacks", "/api/v1/usersx"})
    @DisplayName("서비스 API와 health는 세지 않는다")
    void ignoresOtherPaths(final String path) {
        for (int i = 0; i < 300; i++) {
            assertThat(status("GET", path, CLIENT)).isNull();
        }
    }

    @Test
    @DisplayName("로그인한 요청은 세지 않지만, 로그인 경로는 토큰이 실려 있어도 센다")
    void countsLoginEvenWithToken() {
        for (int i = 0; i < 300; i++) {
            assertThat(run(request("GET", "/api/v1/users/42", CLIENT).header("X-User-Id", "42")).getResponse().getStatusCode()).isNull();
        }
        for (int i = 0; i < 10; i++) {
            run(request("POST", "/api/v1/auth/login", CLIENT).header("X-User-Id", "42"));
        }

        assertThat(run(request("POST", "/api/v1/auth/login", CLIENT).header("X-User-Id", "42")).getResponse().getStatusCode())
                .isEqualTo(HttpStatus.TOO_MANY_REQUESTS);
    }

    @Test
    @DisplayName("429는 Retry-After와 게이트웨이 오류 JSON을 싣고, 로그는 가린 주소와 묶음만 분당 한 줄이다")
    void writesProblemAndLogsOncePerMinute() {
        String pendingValue = UUID.randomUUID().toString().replace("-", "");
        MockServerWebExchange last = null;
        for (int i = 0; i < 50; i++) {
            last = run(request("GET", "/api/v1/auth/oauth/pending/" + pendingValue, CLIENT));
        }

        assertThat(last.getResponse().getHeaders().getFirst("Retry-After")).isEqualTo("2");
        assertThat(last.getResponse().getHeaders().getCacheControl()).isEqualTo("no-store");
        assertThat(last.getResponse().getBodyAsString().block())
                .contains("\"code\":\"GATEWAY429\"").contains("\"status\":429").contains("요청이 너무 많아요");
        assertThat(logs.list).hasSize(1);
        assertThat(logs.list.get(0).getFormattedMessage()).isEqualTo("[PublicAuthRateLimitFilter] 요청 수 제한 client=192.0.2.* group=LOOKUP");

        now.addAndGet(Duration.ofMinutes(1).toNanos());
        for (int i = 0; i < 50; i++) {
            run(request("GET", "/api/v1/auth/oauth/pending/" + pendingValue, CLIENT));
        }
        assertThat(logs.list).hasSize(2);
    }

    @Test
    @DisplayName("silent의 429가 싣는 Retry-After는 20초 이하다")
    void silentRetryAfterIsAtMost20Seconds() {
        MockServerWebExchange last = null;
        for (int i = 0; i < 121; i++) {
            last = run(request("POST", "/api/v1/auth/silent", CLIENT));
        }

        assertThat(last.getResponse().getStatusCode()).isEqualTo(HttpStatus.TOO_MANY_REQUESTS);
        assertThat(Long.parseLong(last.getResponse().getHeaders().getFirst("Retry-After"))).isBetween(1L, 20L);
    }

    @Test
    @DisplayName("1보다 작은 한도는 받지 않는다")
    void rejectsLimitsBelowOne() {
        assertThatThrownBy(() -> new AuthRateLimitProperties(0, 120, 30, 120, 1000)).isInstanceOf(IllegalArgumentException.class);
        assertThatThrownBy(() -> new AuthRateLimitProperties(10, 120, 30, 120, 0)).isInstanceOf(IllegalArgumentException.class);
    }

    private Object status(final String method, final String path, final String client) {
        return run(request(method, path, client)).getResponse().getStatusCode();
    }

    private static MockServerHttpRequest.BodyBuilder request(final String method, final String path, final String client) {
        return MockServerHttpRequest.method(HttpMethod.valueOf(method), path).header("X-Real-Ip", client);
    }

    private MockServerWebExchange run(final MockServerHttpRequest.BaseBuilder<?> request) {
        MockServerWebExchange exchange = MockServerWebExchange.from(request.build());
        filter.filter(exchange, forwarded -> Mono.empty()).block();
        return exchange;
    }

    private static Logger logger() {
        return (Logger) LoggerFactory.getLogger(PublicAuthRateLimitFilter.class);
    }
}
