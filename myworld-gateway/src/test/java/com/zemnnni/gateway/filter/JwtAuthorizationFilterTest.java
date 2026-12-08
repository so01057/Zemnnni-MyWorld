package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.context.support.ResourceBundleMessageSource;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.publisher.Mono;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.argThat;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

@ExtendWith(MockitoExtension.class)
class JwtAuthorizationFilterTest {

    private static final String USER_ID = "01hqp15abcde1234567890efgh";

    @Mock
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @Mock
    private ReactiveValueOperations<String, String> valueOperations;

    private JwtAuthorizationFilter filter;

    @BeforeEach
    void setUp() {
        ResourceBundleMessageSource messageSource = new ResourceBundleMessageSource();
        messageSource.setBasenames("common-messages");
        messageSource.setDefaultEncoding("UTF-8");
        filter = new JwtAuthorizationFilter(reactiveStringRedisTemplate, new GatewayProblemWriter(messageSource));
    }

    @Test
    @DisplayName("로그아웃 마커가 없으면 정상 토큰 요청을 통과시킨다")
    void allowsRequest_whenNoLogoutMarker() {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        MockServerWebExchange exchange = buildExchange(token);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.empty());
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("로그아웃 이전에 발급된 토큰은 만료 전이라도 401로 즉시 차단한다")
    void blocksRequest_whenTokenIssuedBeforeLogout() {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        long logoutMarker = System.currentTimeMillis() + 60_000; /* 토큰 발급 이후 시점에 로그아웃했다고 가정 */
        MockServerWebExchange exchange = buildExchange(token);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.just(String.valueOf(logoutMarker)));

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        assertProblemBody(exchange);
    }

    @Test
    @DisplayName("토큰 없이 보호 자원을 요청하면 401과 ProblemDetail 본문(COMMON401)으로 거절한다 (A-3 TC-009)")
    void blocksRequestWithoutToken_withProblemBody() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/portfolios")
                .header("X-Trace-Id", "trace-gateway-1").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        String body = assertProblemBody(exchange);
        assertThat(body.contains("\"traceId\":\"trace-gateway-1\"")).as(body).isTrue();
        assertThat(body.contains("\"detail\":\"로그인이 필요합니다.\"")).as(body).isTrue();
    }

    private String assertProblemBody(final MockServerWebExchange exchange) {
        assertThat(exchange.getResponse().getHeaders().getContentType()).isEqualTo(MediaType.APPLICATION_PROBLEM_JSON);
        String body = exchange.getResponse().getBodyAsString().block();
        assertThat(body != null && body.contains("\"code\":\"COMMON401\"") && body.contains("\"status\":401")).as(body).isTrue();
        return body;
    }

    @Test
    @DisplayName("로그아웃 이후 재로그인으로 새로 발급된 토큰은 정상 통과한다")
    void allowsRequest_whenTokenIssuedAfterLogout() {
        /* given */
        long logoutMarker = System.currentTimeMillis() - 60_000; /* 1분 전에 로그아웃 */
        String token = JwtUtils.generateToken(USER_ID, "USER"); /* 로그아웃 이후 재발급된 토큰 */
        MockServerWebExchange exchange = buildExchange(token);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.just(String.valueOf(logoutMarker)));
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {"/health", "/auth/health", "/portfolio/health", "/invest/health", "/plan/health", "/blog/health"})
    @DisplayName("서비스 헬스 체크 경로는 토큰 없이 통과한다 (k8s probe, 외부 모니터링)")
    void allowsHealthCheckWithoutToken(final String path) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get(path).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {"GET", "POST", "PUT", "DELETE"})
    @DisplayName("블로그 API는 공개 서비스라 어떤 메서드든 토큰 없이 통과하고, 사용자 헤더는 붙지 않는다")
    void allowsBlogWithoutToken(final String method) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.method(HttpMethod.valueOf(method), "/api/v1/blog/posts").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(argThat(forwarded -> forwarded.getRequest().getHeaders().getFirst("X-User-Id") == null));
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/plan/events", "/api/v1/plan/health", "/plan/health/extra", "/api/v1/blogger"})
    @DisplayName("헬스 체크 모양이 아닌 경로는 토큰 없이 401로 막힌다")
    void blocksOtherPathsWithoutToken(final String path) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get(path).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
    }

    private MockServerWebExchange buildExchange(final String token) {
        MockServerHttpRequest request = MockServerHttpRequest
                .get("/api/v1/portfolios")
                .header("Authorization", "Bearer " + token)
                .build();
        return MockServerWebExchange.from(request);
    }
}
