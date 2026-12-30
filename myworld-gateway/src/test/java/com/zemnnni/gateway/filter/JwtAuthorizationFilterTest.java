package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.JwtUtils;
import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import io.jsonwebtoken.Claims;
import io.jsonwebtoken.Jwts;
import io.jsonwebtoken.security.Keys;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.slf4j.LoggerFactory;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.context.support.ResourceBundleMessageSource;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import org.springframework.web.server.ServerWebExchange;
import org.springframework.web.util.pattern.PathPattern;
import org.springframework.web.util.pattern.PathPatternParser;
import reactor.core.publisher.Mono;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Date;
import java.util.List;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.argThat;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

@ExtendWith(MockitoExtension.class)
class JwtAuthorizationFilterTest {

    private static final String USER_ID = "01hqp15abcde1234567890efgh";
    private static final String OWNER_ID = "01hqp15owner1234567890efgh";
    private static final String YUUNNMY_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String YUUNNMY_OTHER_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8DA";

    /* gateway 라우트 술어 Path=/api/v1/invest/** 와 같은 패턴 */
    private static final PathPattern INVEST_ROUTE = PathPatternParser.defaultInstance.parse("/api/v1/invest/**");

    /* gateway 라우트 술어 Path=/api/v1/yuunnmy/** 와 같은 패턴 */
    private static final PathPattern YUUNNMY_ROUTE = PathPatternParser.defaultInstance.parse("/api/v1/yuunnmy/**");

    @Mock
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @Mock
    private ReactiveValueOperations<String, String> valueOperations;

    /* 대기 토큰 모양(영문·숫자 32자)의 지어낸 값. 실행 때마다 새로 만든다 */
    private final String pendingToken = UUID.randomUUID().toString().replace("-", "");

    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();

    private JwtAuthorizationFilter filter;

    @BeforeEach
    void setUp() {
        filter = newFilter(true, OWNER_ID);
        logs.start();
        ((Logger) LoggerFactory.getLogger(JwtAuthorizationFilter.class)).addAppender(logs);
    }

    @AfterEach
    void detachLogs() {
        ((Logger) LoggerFactory.getLogger(JwtAuthorizationFilter.class)).detachAppender(logs);
    }

    private JwtAuthorizationFilter newFilter(final boolean investOwnerCheckEnabled, final String investOwnerUserId) {
        return newFilter(investOwnerCheckEnabled, investOwnerUserId, true, YUUNNMY_OTHER_ID + " , " + YUUNNMY_ID);
    }

    private JwtAuthorizationFilter newFilter(final boolean investOwnerCheckEnabled, final String investOwnerUserId,
                                             final boolean yuunnmyAllowedCheckEnabled, final String yuunnmyAllowedUserIds) {
        ResourceBundleMessageSource messageSource = new ResourceBundleMessageSource();
        messageSource.setBasenames("common-messages");
        messageSource.setDefaultEncoding("UTF-8");
        RedisValueLookup lookup = new RedisValueLookup(reactiveStringRedisTemplate);
        ApiKeyAuthenticator apiKeys = new ApiKeyAuthenticator(lookup, reactiveStringRedisTemplate,
                new ApiKeyRateLimitProperties(60, 20, 1000), System::nanoTime);
        return new JwtAuthorizationFilter(lookup, apiKeys, new GatewayProblemWriter(messageSource),
                investOwnerCheckEnabled, investOwnerUserId, yuunnmyAllowedCheckEnabled, yuunnmyAllowedUserIds);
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
        assertThat(exchange.getResponse().getHeaders().getCacheControl()).isEqualTo("no-store");
        assertThat(exchange.getResponse().getHeaders().getFirst("X-Content-Type-Options")).isEqualTo("nosniff");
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

    @Test
    @DisplayName("로그아웃 요청은 로그아웃 이전에 발급된 토큰이 실려 있어도 사용자 헤더 없이 auth로 넘긴다")
    void forwardsLogoutWithoutUserHeaders_whenTokenIssuedBeforeLogout() {
        /* given */
        MockServerWebExchange exchange = forgedHeaderExchange(HttpMethod.POST, "/api/v1/auth/logout", JwtUtils.generateToken(USER_ID, "USER"));
        stubLogoutAt(System.currentTimeMillis() + 60_000);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertNoUserHeaders(forwarded);
        assertThat(forwarded.getFirst(HttpHeaders.COOKIE)).isEqualTo("refreshToken=made-up");
    }

    @ParameterizedTest
    @ValueSource(strings = {"expired", "badSignature", "malformed"})
    @DisplayName("로그아웃 요청은 만료되거나 서명이 틀리거나 모양이 깨진 토큰이 실려 있어도 사용자 헤더 없이 auth로 넘긴다")
    void forwardsLogoutWithoutUserHeaders_whenTokenCannotBeVerified(final String kind) {
        /* given */
        MockServerWebExchange exchange = forgedHeaderExchange(HttpMethod.POST, "/api/v1/auth/logout", unverifiableToken(kind));
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertNoUserHeaders(forwardedHeaders(chain));
        verifyNoInteractions(reactiveStringRedisTemplate);
    }

    @Test
    @DisplayName("로그아웃 요청에 쓸 수 있는 토큰이 실려 있으면 토큰의 사용자 헤더를 붙여 넘긴다")
    void forwardsLogoutWithUserHeaders_whenTokenIsValid() {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);
        MockServerWebExchange exchange = forgedHeaderExchange(HttpMethod.POST, "/api/v1/auth/logout", token);
        stubLogoutAt(System.currentTimeMillis() - 60_000);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertThat(forwarded.get(AuthConstants.HEADER_USER_ID)).containsExactly(USER_ID);
        assertThat(forwarded.get(AuthConstants.HEADER_USER_ROLE)).containsExactly("USER");
        assertThat(forwarded.get(JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT))
                .containsExactly(String.valueOf(claims.getIssuedAt().getTime() / 1000L));
        assertThat(forwarded.get(JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP))
                .containsExactly(String.valueOf(claims.getExpiration().getTime() / 1000L));
    }

    @ParameterizedTest
    @ValueSource(strings = {"GET /api/v1/portfolios", "POST /api/v1/portfolios", "GET /api/v1/auth/logout",
            "POST /api/v1/auth/logout/", "POST /api/v1/auth/logout/all",
            "POST /api/v1/auth/silent", "POST /api/v1/auth/login", "GET /api/v1/blog/posts"})
    @DisplayName("로그아웃 이전에 발급된 토큰은 로그아웃 요청이 아니면 공개 경로라도 401로 차단한다")
    void blocksOtherRequests_whenTokenIssuedBeforeLogout(final String methodAndPath) {
        /* given */
        String[] parts = methodAndPath.split(" ");
        MockServerWebExchange exchange = forgedHeaderExchange(HttpMethod.valueOf(parts[0]), parts[1], JwtUtils.generateToken(USER_ID, "USER"));
        stubLogoutAt(System.currentTimeMillis() + 60_000);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).as(methodAndPath).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        assertProblemBody(exchange);
    }

    @ParameterizedTest
    @ValueSource(strings = {"/health", "/auth/health", "/portfolio/health", "/invest/health", "/plan/health", "/blog/health", "/yuunnmy/health"})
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
    @ValueSource(strings = {"/api/v1/auth/toss/request", "/api/v1/auth/toss/confirm"})
    @DisplayName("본인 확인 경로는 공개 경로가 아니라 토큰이 없으면 401이다")
    void blocksIdentityVerificationWithoutToken(final String path) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.post(path).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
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
    @ValueSource(strings = {"/api/v1/plan/events", "/api/v1/plan/health", "/plan/health/extra", "/api/v1/blogger",
            "/api/v1/yuunnmy/health", "/api/v1/yuunnmy/membership/status", "/yuunnmy/health/extra"})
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

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/invest/dashboard", "/api/v1/invest", "/api/v1/invest/admin/grades"})
    @DisplayName("invest API는 주인 토큰이면 통과하고 X-User-Id를 붙인다")
    void allowsInvest_forOwner(final String path) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken(path, OWNER_ID, "USER");
        GatewayFilterChain chain = passingChain(OWNER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(argThat(forwarded -> OWNER_ID.equals(forwarded.getRequest().getHeaders().getFirst("X-User-Id"))));
    }

    @ParameterizedTest
    @ValueSource(strings = {"USER", "ADMIN"})
    @DisplayName("invest API는 주인이 아니면 USER든 ADMIN이든 403(COMMON403)이다")
    void blocksInvest_forNonOwner(final String role) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/dashboard", USER_ID, role);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
    }

    @Test
    @DisplayName("invest 실시간 스트림(SSE)도 헤더 토큰이 주인이 아니면 403이다")
    void blocksInvestSse_forNonOwnerHeaderToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/dashboard/stream?interval=5", USER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
    }

    @Test
    @DisplayName("invest 실시간 스트림(SSE)은 헤더의 주인 토큰이면 통과하고 X-User-Id를 붙인다")
    void allowsInvestSse_forOwnerHeaderToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/dashboard/stream?interval=5", OWNER_ID, "USER");
        GatewayFilterChain chain = passingChain(OWNER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertThat(forwardedHeaders(chain).getFirst("X-User-Id")).isEqualTo(OWNER_ID);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/api/v1/invest/dashboard/stream",
            "/api/v1/invest/dashboard",
            "/api/v1/yuunnmy/review/reviews",
            "/api/v1/notify/stream",
            "/api/v1/notify/rooms",
            "/api/v1/plan/events",
            "/api/v1/portfolios"})
    @DisplayName("주소의 access_token만으로는 어떤 보호 경로도 인증되지 않고 401이다(검사를 모두 꺼도 같다)")
    void rejectsQueryTokenOnly_onProtectedPaths(final String path) {
        /* given: 쿼리 토큰을 받는다면 그대로 통과할 조건(유효한 토큰, 주인·허용 목록 검사 끔) */
        JwtAuthorizationFilter openFilter = newFilter(false, "", false, "");
        String token = JwtUtils.generateToken(OWNER_ID, "ADMIN");
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.method(HttpMethod.GET, URI.create(path + "?access_token=" + token)).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        openFilter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        assertProblemBody(exchange);
        verifyNoInteractions(reactiveStringRedisTemplate);
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "   ", "Basic abc", "bearer"})
    @DisplayName("Authorization 헤더가 비었거나 Bearer가 아니면 주소의 access_token이 있어도 401이다")
    void rejectsQueryToken_whenHeaderIsNotBearer(final String authorization) {
        /* given */
        String token = JwtUtils.generateToken(OWNER_ID, "USER");
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.get("/api/v1/invest/dashboard/stream?access_token=" + token)
                        .header("Authorization", authorization).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        verifyNoInteractions(reactiveStringRedisTemplate);
    }

    @Test
    @DisplayName("주소에 주인 토큰을 붙여도 헤더의 비주인 토큰으로 판단해 invest에서 403이다")
    void ignoresQueryToken_whenHeaderTokenIsPresent() {
        /* given */
        String ownerToken = JwtUtils.generateToken(OWNER_ID, "USER");
        MockServerWebExchange exchange = exchangeWithToken(
                "/api/v1/invest/dashboard/stream?access_token=" + ownerToken, USER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/blog/posts", "/api/v1/codes", "/notify/health", "/invest/health"})
    @DisplayName("공개 경로는 주소의 access_token을 읽지 않고 토큰 없는 요청으로 통과시킨다(사용자 헤더 없음)")
    void passesPublicPathWithQueryTokenOnly_asAnonymous(final String path) {
        /* given */
        String token = JwtUtils.generateToken(OWNER_ID, "ADMIN");
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.get(path + "?access_token=" + token).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertNoUserHeaders(forwardedHeaders(chain));
        verifyNoInteractions(reactiveStringRedisTemplate);
    }

    @Test
    @DisplayName("invest API를 토큰 없이 부르면 지금처럼 401이다")
    void blocksInvestWithoutToken() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/invest/dashboard").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
    }

    @Test
    @DisplayName("위조 X-User-Id만 보내면 HeaderSanitizerFilter가 지운 뒤 토큰이 없어 401이다")
    void blocksInvestWithForgedHeaderOnly() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/invest/dashboard")
                .header(AuthConstants.HEADER_USER_ID, OWNER_ID)
                .header(AuthConstants.HEADER_USER_ROLE, "ROLE_ADMIN")
                .build());
        GatewayFilterChain sanitizedChain = mock(GatewayFilterChain.class);
        GatewayFilterChain downstream = mock(GatewayFilterChain.class);
        given(sanitizedChain.filter(any())).willAnswer(invocation -> filter.filter(invocation.getArgument(0), downstream));

        /* when */
        new HeaderSanitizerFilter().filter(exchange, sanitizedChain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(downstream, never()).filter(any());
    }

    @Test
    @DisplayName("카카오 콜백은 공개 경로라 토큰이 없어도 통과한다")
    void allowsKakaoCallbackWithoutToken() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.get("/api/v1/invest/notification/kakao/callback?code=abc").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("카카오 콜백은 주인이 아닌 토큰이 붙어 와도 주인 검사를 하지 않고 통과한다")
    void allowsKakaoCallbackWithNonOwnerToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/notification/kakao/callback", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("/invest/health는 주인이 아닌 토큰이 붙어 와도 통과한다")
    void allowsInvestHealthWithNonOwnerToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/invest/health", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "   "})
    @DisplayName("주인 ID 설정이 비면 invest API는 모든 로그인 사용자에게 403이다(fail-closed)")
    void blocksInvest_whenOwnerIdBlank(final String ownerId) {
        /* given */
        JwtAuthorizationFilter blankOwnerFilter = newFilter(true, ownerId);
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/dashboard", USER_ID, "ADMIN");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        blankOwnerFilter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
    }

    @Test
    @DisplayName("주인 검사가 꺼져 있으면(로컬 전용) 주인이 아니어도 invest API를 통과한다")
    void allowsInvest_whenOwnerCheckDisabled() {
        /* given */
        JwtAuthorizationFilter disabledFilter = newFilter(false, "");
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/dashboard", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        disabledFilter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/portfolios", "/api/v1/plan/calendars", "/api/v1/investments", "/api/v1/invest-x"})
    @DisplayName("invest가 아닌 경로는 주인 검사의 영향을 받지 않는다")
    void allowsNonInvestPaths_forNonOwner(final String path) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken(path, USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/api/v1/inv%65st/dashboard",
            "/api/v1/invest/"})
    @DisplayName("invest 라우트로 가는 인코딩·끝 슬래시 변형도 주인이 아니면 403이다")
    void blocksInvestPathVariants_forNonOwner(final String path) {
        /* given */
        MockServerWebExchange exchange = rawExchangeWithToken(path, USER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertRoutesToInvest(exchange);
        assertForbidden(exchange, chain);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/API/v1/invest/dashboard",
            "/api/v1/invest%3Bx=1/dashboard",
            "//api/v1/invest/dashboard",
            "/api/v1/investments"})
    @DisplayName("invest 라우트 술어에 맞지 않는 변형은 invest로 가지 않고, investments는 비주인도 통과한다")
    void nonMatchingVariants_doNotRouteToInvest(final String path) {
        /* given */
        MockServerWebExchange exchange = rawExchangeWithToken(path, USER_ID, "USER");

        /* then */
        assertThat(INVEST_ROUTE.matches(exchange.getRequest().getPath().pathWithinApplication())).as(path).isFalse();
        if ("/api/v1/investments".equals(path)) {
            GatewayFilterChain chain = passingChain(USER_ID);
            filter.filter(exchange, chain).block();
            assertThat(exchange.getResponse().getStatusCode()).isNull();
            verify(chain).filter(any());
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {"USER", "ADMIN"})
    @DisplayName("yuunnmy API는 허용 목록의 사용자면 USER든 ADMIN이든 통과하고 X-User-Id를 붙인다")
    void allowsYuunnmy_forAllowedUser(final String role) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/review/reviews", YUUNNMY_ID, role);
        GatewayFilterChain chain = passingChain(YUUNNMY_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(argThat(forwarded -> YUUNNMY_ID.equals(forwarded.getRequest().getHeaders().getFirst("X-User-Id"))));
    }

    @ParameterizedTest
    @ValueSource(strings = {"USER", "ADMIN"})
    @DisplayName("yuunnmy API는 허용 목록에 없으면 USER든 ADMIN이든 404(COMMON404)다")
    void blocksYuunnmy_forNotAllowedUser(final String role) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/membership/join", USER_ID, role);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @Test
    @DisplayName("invest 주인이라도 yuunnmy 허용 목록에 없으면 yuunnmy에서 404다")
    void blocksYuunnmy_forInvestOwnerNotInList() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/review/reviews", OWNER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(OWNER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "   ", " , ,"})
    @DisplayName("yuunnmy 허용 목록이 비면 ADMIN을 포함해 모든 로그인 사용자에게 404다(fail-closed)")
    void blocksYuunnmy_whenAllowedListBlank(final String allowed) {
        /* given */
        JwtAuthorizationFilter blankListFilter = newFilter(true, OWNER_ID, true, allowed);
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/membership/status", USER_ID, "ADMIN");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        blankListFilter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @Test
    @DisplayName("yuunnmy 허용 사용자 검사가 꺼져 있으면(로컬 전용) 목록에 없어도 통과한다")
    void allowsYuunnmy_whenCheckDisabled() {
        /* given */
        JwtAuthorizationFilter disabledFilter = newFilter(true, OWNER_ID, false, "");
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/membership/status", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        disabledFilter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("yuunnmy API를 토큰 없이 부르면 401이다")
    void blocksYuunnmyWithoutToken() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.post("/api/v1/yuunnmy/review/reviews").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
    }

    @Test
    @DisplayName("/yuunnmy/health는 허용 목록에 없는 토큰이 붙어 와도 통과한다")
    void allowsYuunnmyHealthWithNotAllowedToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/yuunnmy/health", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("주소에 허용 사용자의 토큰을 붙여도 헤더 토큰이 허용 목록에 없으면 yuunnmy에서 404다")
    void blocksYuunnmy_forNotAllowedHeaderToken_evenWithAllowedQueryToken() {
        /* given */
        String allowedToken = JwtUtils.generateToken(YUUNNMY_ID, "USER");
        MockServerWebExchange exchange = exchangeWithToken(
                "/api/v1/yuunnmy/review/reviews?access_token=" + allowedToken, USER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/api/v1/yuunnmy",
            "/api/v1/yuunnmy/",
            "/api/v1/yuunnm%79/review/reviews",
            "/api/v1/yuunnmy/health"})
    @DisplayName("yuunnmy 라우트로 가는 인코딩·끝 슬래시 변형도 허용 목록에 없으면 404다")
    void blocksYuunnmyPathVariants_forNotAllowedUser(final String path) {
        /* given */
        MockServerWebExchange exchange = rawExchangeWithToken(path, USER_ID, "ADMIN");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @Test
    @DisplayName("서명은 맞지만 sub가 없는 토큰으로 yuunnmy API를 부르면 404다")
    void blocksYuunnmy_forTokenWithoutSubject() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/yuunnmy/review/reviews", null, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertNotFound(exchange, chain);
    }

    @Test
    @DisplayName("서명은 맞지만 sub가 없는 토큰으로 invest API를 부르면 지금처럼 403이다")
    void blocksInvest_forTokenWithoutSubject() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/accounts", null, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
    }

    @ParameterizedTest
    @ValueSource(strings = {"/API/v1/yuunnmy/review/reviews", "/api/v1/YUUNNMY/review/reviews", "/api/v1/yuunnmy%3Bx=1/review/reviews"})
    @DisplayName("대소문자·인코딩된 ; 변형은 yuunnmy 라우트에 맞지 않아 yuunnmy로 가지 않는다")
    void nonMatchingVariants_doNotRouteToYuunnmy(final String path) {
        /* given */
        MockServerWebExchange exchange = rawExchangeWithToken(path, USER_ID, "USER");

        /* then */
        assertThat(YUUNNMY_ROUTE.matches(exchange.getRequest().getPath().pathWithinApplication())).as(path).isFalse();
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/yuunnmyx/reviews", "/api/v1/blog/posts", "/api/v1/plan/calendars"})
    @DisplayName("yuunnmy가 아닌 경로는 허용 사용자 검사의 영향을 받지 않는다")
    void allowsNonYuunnmyPaths_forNotAllowedUser(final String path) {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken(path, USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        verify(chain).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/portfolios", "/api/v1/notify/stream", "/api/v1/blog/posts"})
    @DisplayName("인증된 요청에 토큰의 발급·만료 시각을 초 단위 유닉스 시각으로 하나씩 붙인다(보호 경로와 공개 경로 모두)")
    void addsTokenTimes_fromTokenClaims(final String path) {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.get(path).header("Authorization", "Bearer " + token).build());
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertThat(forwarded.get("X-User-Token-Iat")).containsExactly(String.valueOf(claims.getIssuedAt().getTime() / 1000L));
        assertThat(forwarded.get("X-User-Token-Exp")).containsExactly(String.valueOf(claims.getExpiration().getTime() / 1000L));
        assertThat(claims.getExpiration().getTime() - claims.getIssuedAt().getTime()).isEqualTo(JwtUtils.getExpirationTimeMs());
    }

    @Test
    @DisplayName("밖에서 보낸 발급·만료 시각 헤더는 대소문자가 다르거나 여러 번 와도 토큰의 값 하나로 바뀐다")
    void replacesForgedTokenTimes_withTokenClaims() {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/notify/stream")
                .header("Authorization", "Bearer " + token)
                .header("x-user-token-iat", "1")
                .header("X-USER-TOKEN-IAT", "2")
                .header("X-User-Token-Exp", "9999999999", "9999999998")
                .header("x-USER-token-EXP", "9999999997")
                .build());
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertThat(forwarded.get("X-User-Token-Iat")).containsExactly(String.valueOf(claims.getIssuedAt().getTime() / 1000L));
        assertThat(forwarded.get("X-User-Token-Exp")).containsExactly(String.valueOf(claims.getExpiration().getTime() / 1000L));
    }

    @Test
    @DisplayName("헤더 세척 필터 없이도 인증된 요청의 발급·만료 시각 헤더는 토큰의 값 하나로 덮인다")
    void overwritesForgedTokenTimes_withoutSanitizer() {
        /* given */
        String token = JwtUtils.generateToken(USER_ID, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/notify/stream")
                .header("Authorization", "Bearer " + token)
                .header("x-user-token-iat", "1", "2")
                .header("X-USER-TOKEN-EXP", "9999999999", "9999999998")
                .build());
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertThat(forwarded.get("X-User-Token-Iat")).containsExactly(String.valueOf(claims.getIssuedAt().getTime() / 1000L));
        assertThat(forwarded.get("X-User-Token-Exp")).containsExactly(String.valueOf(claims.getExpiration().getTime() / 1000L));
    }

    @Test
    @DisplayName("토큰에 발급·만료 시각이 없으면 밖에서 보낸 값을 지우고 헤더를 붙이지 않는다")
    void removesForgedTokenTimes_whenTokenHasNoTimes() {
        /* given */
        String token = Jwts.builder().subject(USER_ID).claim("role", "USER")
                .signWith(Keys.hmacShaKeyFor(System.getenv("JWT_SECRET").getBytes(StandardCharsets.UTF_8))).compact();
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/portfolios")
                .header("Authorization", "Bearer " + token)
                .header("X-User-Token-Iat", "1")
                .header("x-user-token-exp", "9999999999")
                .build());
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        HttpHeaders forwarded = forwardedHeaders(chain);
        assertThat(forwarded.getFirst("X-User-Id")).isEqualTo(USER_ID);
        assertThat(forwarded.containsKey("X-User-Token-Iat")).isFalse();
        assertThat(forwarded.containsKey("X-User-Token-Exp")).isFalse();
    }

    @ParameterizedTest
    @ValueSource(strings = {"/api/v1/blog/posts", "/notify/health", "/health", "/api/v1/codes", "/oauth2/authorization/kakao"})
    @DisplayName("공개 경로를 토큰 없이 부르면 밖에서 보낸 발급·만료 시각 헤더가 대소문자·중복과 상관없이 지워진다")
    void stripsForgedTokenTimes_onPublicPathWithoutToken(final String path) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get(path)
                .header("X-User-Token-Iat", "1")
                .header("x-user-token-iat", "2")
                .header("X-USER-TOKEN-EXP", "9999999999", "9999999998")
                .header("x-User-Token-Exp", "9999999997")
                .build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertNoUserHeaders(forwardedHeaders(chain));
    }

    @ParameterizedTest
    @ValueSource(strings = {"not-a-jwt", "eyJhbGciOiJub25lIn0.eyJzdWIiOiJ4In0."})
    @DisplayName("공개 경로를 틀린 토큰으로 부르면 통과하지만 밖에서 보낸 발급·만료 시각 헤더는 지워진다")
    void stripsForgedTokenTimes_onPublicPathWithInvalidToken(final String token) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/blog/posts")
                .header("Authorization", "Bearer " + token)
                .header("X-User-Id", OWNER_ID)
                .header("X-User-Token-Iat", "1")
                .header("x-user-token-exp", "9999999999", "9999999998")
                .build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertNoUserHeaders(forwardedHeaders(chain));
    }

    @Test
    @DisplayName("토큰 없이 발급·만료 시각 헤더만 보내면 보호 경로는 지금처럼 401이다")
    void blocksForgedTokenTimesWithoutToken() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/notify/stream")
                .header("X-User-Token-Iat", "1")
                .header("X-User-Token-Exp", "9999999999")
                .build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "GET /api/v1/auth/oauth/pending/{t}",
            "POST /api/v1/auth/oauth/confirm/{t}",
            "POST /api/v1/auth/oauth/register"})
    @DisplayName("소셜 로그인 확인 경로 셋은 토큰 없이 통과하고, 밖에서 보낸 X-User-* 헤더는 지워진다")
    void allowsOAuthConfirmationPathsWithoutToken(final String request) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(oauthRequest(request)
                .header("X-User-Id", OWNER_ID)
                .header("x-user-role", "ROLE_ADMIN")
                .header("X-USER-TOKEN-IAT", "1")
                .header("X-User-Token-Exp", "9999999999")
                .build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertNoUserHeaders(forwardedHeaders(chain));
        verifyNoInteractions(reactiveStringRedisTemplate);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "POST /api/v1/auth/oauth/pending/{t}",
            "PUT /api/v1/auth/oauth/pending/{t}",
            "DELETE /api/v1/auth/oauth/pending/{t}",
            "HEAD /api/v1/auth/oauth/pending/{t}",
            "GET /api/v1/auth/oauth/confirm/{t}",
            "PUT /api/v1/auth/oauth/confirm/{t}",
            "DELETE /api/v1/auth/oauth/confirm/{t}",
            "GET /api/v1/auth/oauth/register",
            "PUT /api/v1/auth/oauth/register",
            "PATCH /api/v1/auth/oauth/register",
            "DELETE /api/v1/auth/oauth/register"})
    @DisplayName("소셜 로그인 확인 경로도 정해진 메서드가 아니면 토큰 없이 401이다")
    void blocksOAuthConfirmationPaths_withOtherMethods(final String request) {
        assertUnauthorizedWithoutToken(request);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "GET /api/v1/auth/oauth/connections",
            "POST /api/v1/auth/oauth/connections",
            "GET /api/v1/auth/oauth",
            "GET /api/v1/auth/oauth/",
            "GET /api/v1/auth/oauth/pending",
            "GET /api/v1/auth/oauth/pending/",
            "GET /api/v1/auth/oauth/pending/{t}/",
            "GET /api/v1/auth/oauth/pending/{t}/extra",
            "GET /api/v1/auth/oauth/pending/{t}.json",
            "GET //api/v1/auth/oauth/pending/{t}",
            "GET /API/v1/auth/oauth/pending/{t}",
            "GET /api/v1/auth/oauth/Pending/{t}",
            "GET /api/v1/auth/oauth/pending-x/{t}",
            "POST /api/v1/auth/oauth/confirm",
            "POST /api/v1/auth/oauth/confirm/",
            "POST /api/v1/auth/oauth/confirm/{t}/",
            "POST /api/v1/auth/oauth/confirm/{t}/extra",
            "POST /api/v1/auth/oauth/confirm/{t}.json",
            "POST /api/v1/auth/oauth/register/",
            "POST /api/v1/auth/oauth/register/extra",
            "POST /api/v1/auth/oauth/register.json",
            "POST /api/v1/auth/oauth/registers"})
    @DisplayName("소셜 로그인 확인 경로와 모양이 정확히 같지 않은 경로(덧붙은 마디, 확장자)는 토큰 없이 401이다")
    void blocksOAuthPathVariantsWithoutToken(final String request) {
        assertUnauthorizedWithoutToken(request);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "GET /api/v1/auth/oauth/pending/..",
            "GET /api/v1/auth/oauth/pending/.",
            "GET /api/v1/auth/oauth/pending/../connections",
            "GET /api/v1/auth/oauth/pending/..;/connections",
            "GET /api/v1/auth/oauth/pending/.;x=1/connections",
            "GET /api/v1/auth/oauth/pending/;x=1/connections",
            "GET /api/v1/auth/oauth/pending/%2e%2e",
            "GET /api/v1/auth/oauth/pending/%2E%2E/connections",
            "GET /api/v1/auth/oauth/pending/%2e%2e%2fconnections",
            "GET /api/v1/auth/oauth/pending/..%2Fconnections",
            "GET /api/v1/auth/oauth/pending/..%5cconnections",
            "GET /api/v1/auth/oauth/pending/..%5Cconnections",
            "GET /api/v1/auth/oauth/pending/{t}%2Fextra",
            "GET /api/v1/auth/oauth/pending/{t}%2fextra",
            "GET /api/v1/auth/oauth/pending/{t}%00",
            "GET /api/v1/auth/oauth/pending%2F{t}",
            "GET /api/v1/auth/oauth//pending/{t}",
            "GET /api/v1/auth/oauth/x/../pending/{t}",
            "GET /api/v1/auth/oauth/./pending/{t}",
            "POST /api/v1/auth/oauth/confirm/..%2Fconnections",
            "POST /api/v1/auth/oauth/confirm/{t}%2Fextra",
            "POST /api/v1/auth/oauth/confirm%2F{t}",
            "POST /api/v1/auth/oauth/register%2F",
            "POST /api/v1/auth/oauth/register%2Fextra",
            "POST /api/v1/auth/oauth//register",
            "POST /api/v1/auth/oauth/x/../register",
            "POST /api/v1/auth/login//",
            "GET /api/v1/blog/../plan/events",
            "GET /api/v1/blog/..%2fplan/events",
            "GET /api/v1/users/icon-files/..%5c{t}",
            "GET /api/v1/users/icon-files/%2e%2e/{t}",
            "GET /api/v1/invest;x=%2F/dashboard",
            "GET /api;x=%2Fv1/v1/invest/dashboard",
            "GET /api/v1/invest//dashboard",
            "GET /api/v1/yuunnmy;x=%2F/review/reviews",
            "GET /api/v1/yuunnmy%2Freview/reviews",
            "GET /api/v1/yuunnmy//review/reviews",
            "GET /api/v1/invest;x=1/dashboard/stream",
            "GET /api/v1/invest;x=1/dashboard",
            "GET /api/v1/invest;/admin/grades",
            "GET /api/v1/invest;x=1",
            "GET /api/v1/inv%65st;x=1/dashboard",
            "GET /api/v1/invest;x=1/notification/kakao/callback",
            "GET /api/v1/invest/dashboard;x=1",
            "GET /api/v1;x=1/invest/dashboard",
            "GET /api;x=1/v1/invest/dashboard",
            "GET /api/v1/yuunnmy;x=1/review/reviews",
            "GET /api/v1/yuunnmy;/admin/policies",
            "GET /api/v1/yuunnmy;x=1",
            "GET /api/v1;x=1/yuunnmy/membership/join",
            "GET /api;x=1/v1/yuunnmy/membership/join",
            "GET /api/v1/yuunnm%79;x=1/review/reviews",
            "GET /api/v1/yuunnmy/review/reviews;x=1",
            "GET /api/v1/auth/oauth/pending/{t};x=1",
            "GET /api/v1/auth/oauth/pending;x=1/{t}",
            "GET /api/v1/auth/oauth;x=1/pending/{t}",
            "GET /api/v1/auth/oauth/pending/{t}%3Bx=1",
            "POST /api/v1/auth/oauth/confirm/{t};x=1",
            "POST /api/v1/auth/oauth/register;x=1",
            "POST /api/v1/auth/logout;x=1",
            "GET /api/v1/blog/a%3bb",
            "GET /api/v1/blog/a%252fb",
            "GET /api/v1/users/icon-files/a%25",
            "POST /api/v1/auth/login;x=1"})
    @DisplayName("점 조각, 겹친 빗금, 인코딩된 빗금·점·역빗금, NUL, 세미콜론, 디코드 뒤에도 남는 퍼센트가 든 경로는 토큰이 있든 없든 400이다")
    void rejectsUnacceptedPathShapes(final String request) {
        /* given */
        MockServerWebExchange anonymous = MockServerWebExchange.from(oauthRequest(request).build());
        MockServerWebExchange loggedIn = MockServerWebExchange.from(oauthRequest(request)
                .header("Authorization", "Bearer " + JwtUtils.generateToken(OWNER_ID, "ADMIN")).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        runThroughSanitizer(anonymous, chain);
        runThroughSanitizer(loggedIn, chain);

        /* then */
        for (MockServerWebExchange exchange : List.of(anonymous, loggedIn)) {
            assertThat(exchange.getResponse().getStatusCode()).as(request).isEqualTo(HttpStatus.BAD_REQUEST);
            String body = exchange.getResponse().getBodyAsString().block();
            assertThat(body).as(request).contains("\"code\":\"COMMON400\"").contains("\"status\":400");
            assertThat(exchange.getResponse().getHeaders().getCacheControl()).isEqualTo("no-store");
        }
        verify(chain, never()).filter(any());
        verifyNoInteractions(reactiveStringRedisTemplate);
        assertThat(logMessages()).noneMatch(line -> line.contains(pendingToken));
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "GET /api/v1/auth/oauth/%70ending/{t}",
            "POST /api/v1/auth/oauth/%63onfirm/{t}",
            "POST /api/v1/auth/oauth/%72egister"})
    @DisplayName("공개 여부는 디코드한 경로로 판정한다: 글자를 인코딩한 소셜 로그인 확인 경로는 원래 경로와 같게 본다")
    void judgesPublicPathByDecodedPath(final String request) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(oauthRequest(request).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).as(request).isNull();
        verify(chain).filter(any());
    }

    @Test
    @DisplayName("소셜 연동 목록(/api/v1/auth/oauth/connections)은 로그인한 요청만 통과하고 X-User-Id를 붙인다")
    void allowsOAuthConnections_onlyWithToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/auth/oauth/connections", USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertThat(forwardedHeaders(chain).getFirst("X-User-Id")).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("소셜 로그인 확인 경로에 유효한 토큰이 붙어 오면 토큰의 사용자로 헤더를 붙여 통과시킨다")
    void allowsOAuthPendingWithValidToken() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/auth/oauth/pending/" + pendingToken, USER_ID, "USER");
        GatewayFilterChain chain = passingChain(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isNull();
        assertThat(forwardedHeaders(chain).getFirst("X-User-Id")).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("토큰 없는 요청을 막을 때 로그의 주소에서 일회용 값으로 보이는 조각과 쿼리를 남기지 않는다")
    void redactsPathInLog_whenBlockingRequestWithoutToken() {
        /* given */
        String queryValue = UUID.randomUUID().toString().replace("-", "");
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.method(HttpMethod.POST,
                URI.create("/api/v1/auth/oauth/pending/" + pendingToken + "/extra?access_token=" + queryValue)).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(logMessages()).anyMatch(line -> line.contains("path=/api/v1/auth/oauth/pending/{redacted}/extra"));
        assertThat(logMessages()).noneMatch(line -> line.contains(pendingToken) || line.contains(queryValue) || line.contains("access_token"));
    }

    @Test
    @DisplayName("토큰 검증에 실패할 때 로그의 주소에서 일회용 값으로 보이는 조각과 쿼리를 남기지 않는다")
    void redactsPathInLog_whenTokenVerificationFails() {
        /* given */
        String queryValue = UUID.randomUUID().toString().replace("-", "");
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.method(HttpMethod.GET,
                        URI.create("/api/v1/auth/oauth/confirm/" + pendingToken + "?v=" + queryValue + "&next=" + queryValue))
                .header("Authorization", "Bearer not-a-jwt").build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.UNAUTHORIZED);
        assertThat(logMessages()).anyMatch(line -> line.contains("토큰 검증 실패 path=/api/v1/auth/oauth/confirm/{redacted} "));
        assertThat(logMessages()).noneMatch(line -> line.contains(pendingToken) || line.contains(queryValue));
    }

    @Test
    @DisplayName("주인 검사로 막을 때도 로그의 주소는 가린 값이다")
    void redactsPathInLog_whenBlockingByOwnerCheck() {
        /* given */
        MockServerWebExchange exchange = exchangeWithToken("/api/v1/invest/orders/" + pendingToken + "?q=" + pendingToken, USER_ID, "USER");
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        stubNoLogout(USER_ID);

        /* when */
        filter.filter(exchange, chain).block();

        /* then */
        assertForbidden(exchange, chain);
        assertThat(logMessages()).anyMatch(line -> line.contains("path=/api/v1/invest/orders/{redacted}"));
        assertThat(logMessages()).noneMatch(line -> line.contains(pendingToken));
    }

    private MockServerHttpRequest.BodyBuilder oauthRequest(final String methodAndPath) {
        String[] parts = methodAndPath.split(" ", 2);
        return MockServerHttpRequest.method(HttpMethod.valueOf(parts[0]), URI.create(parts[1].replace("{t}", pendingToken)));
    }

    private void assertUnauthorizedWithoutToken(final String methodAndPath) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(oauthRequest(methodAndPath).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);

        /* when */
        runThroughSanitizer(exchange, chain);

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).as(methodAndPath).isEqualTo(HttpStatus.UNAUTHORIZED);
        verify(chain, never()).filter(any());
        assertProblemBody(exchange);
    }

    /* 밖에서 심은 사용자 헤더와 지어낸 쿠키를 함께 실은 요청 */
    private MockServerWebExchange forgedHeaderExchange(final HttpMethod method, final String path, final String token) {
        return MockServerWebExchange.from(MockServerHttpRequest.method(method, URI.create(path))
                .header(HttpHeaders.AUTHORIZATION, "Bearer " + token)
                .header(HttpHeaders.COOKIE, "refreshToken=made-up")
                .header(AuthConstants.HEADER_USER_ID, OWNER_ID)
                .header(AuthConstants.HEADER_USER_ROLE, "ADMIN")
                .header(JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT, "1")
                .header(JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP, "2")
                .build());
    }

    private void stubLogoutAt(final long logoutMarker) {
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.just(String.valueOf(logoutMarker)));
    }

    /* 검증을 지나지 못하는 토큰. 실행 때마다 새로 만든다 */
    private String unverifiableToken(final String kind) {
        long now = System.currentTimeMillis();
        return switch (kind) {
            case "expired" -> Jwts.builder().subject(USER_ID).claim("role", "USER")
                    .issuedAt(new Date(now - 7_200_000)).expiration(new Date(now - 3_600_000))
                    .signWith(Keys.hmacShaKeyFor(System.getenv("JWT_SECRET").getBytes(StandardCharsets.UTF_8))).compact();
            case "badSignature" -> Jwts.builder().subject(USER_ID).claim("role", "USER")
                    .issuedAt(new Date(now)).expiration(new Date(now + 3_600_000))
                    .signWith(Jwts.SIG.HS256.key().build()).compact();
            default -> "not-a-jwt";
        };
    }

    private List<String> logMessages() {
        return logs.list.stream().map(ILoggingEvent::getFormattedMessage).toList();
    }

    /* 실제 순서대로 HeaderSanitizerFilter 다음에 JwtAuthorizationFilter를 돌린다 */
    private void runThroughSanitizer(final MockServerWebExchange exchange, final GatewayFilterChain downstream) {
        GatewayFilterChain sanitizedChain = mock(GatewayFilterChain.class);
        given(sanitizedChain.filter(any())).willAnswer(invocation -> filter.filter(invocation.getArgument(0), downstream));
        new HeaderSanitizerFilter().filter(exchange, sanitizedChain).block();
    }

    @ParameterizedTest
    @CsvSource({"GET,/api/v1/portfolios?q=secret-query", "GET,/api/v1/blog/posts", "POST,/api/v1/auth/logout"})
    @DisplayName("로그아웃 시각이 제한 시간 안에 오지 않으면 어떤 경로든 넘기지 않고 503과 Retry-After로 답하며, 경고 한 줄만 남긴다")
    void answers503_whenLogoutLookupHangs(final String method, final String path) {
        String token = JwtUtils.generateToken(USER_ID, "USER");
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.method(HttpMethod.valueOf(method), URI.create(path))
                .header("Authorization", "Bearer " + token).build());
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.never());

        filter.filter(exchange, chain).block(Duration.ofSeconds(3));

        assertLookupFailed(exchange, chain);
        assertThat(logs.list).singleElement().satisfies(line -> {
            assertThat(line.getLevel()).isEqualTo(Level.WARN);
            assertThat(line.getThrowableProxy()).isNull();
            assertThat(line.getFormattedMessage()).contains("TimeoutException").doesNotContain(token, "secret-query", "\n");
        });
    }

    @Test
    @DisplayName("Redis 조회가 오류로 끝나거나 부르자마자 던져도 503이다")
    void answers503_whenLogoutLookupFails() {
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID)))
                .willReturn(Mono.error(new IllegalStateException("끊김")))
                .willThrow(new IllegalStateException("연결 없음"));

        for (int i = 0; i < 2; i++) {
            MockServerWebExchange exchange = exchangeWithToken("/api/v1/blog/posts", USER_ID, "USER");
            filter.filter(exchange, chain).block();
            assertLookupFailed(exchange, chain);
        }
    }

    @Test
    @DisplayName("silent의 503이 싣는 Retry-After는 20초 이하다")
    void silentRetryAfterIsAtMost20Seconds() {
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.error(new IllegalStateException("made-up")));
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.post("/api/v1/auth/silent")
                .header("Authorization", "Bearer " + JwtUtils.generateToken(USER_ID, "USER")).build());

        filter.filter(exchange, mock(GatewayFilterChain.class)).block();

        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(Long.parseLong(exchange.getResponse().getHeaders().getFirst(HttpHeaders.RETRY_AFTER))).isBetween(1L, 20L);
    }

    @Test
    @DisplayName("제한은 조회에만 걸린다: 뒤 서비스가 2초를 넘겨도 기다리고, 뒤 서비스의 오류는 503으로 바꾸지 않는다")
    void limitDoesNotCoverUpstream() {
        stubNoLogout(USER_ID);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        IllegalStateException upstreamError = new IllegalStateException("뒤 서비스 오류");
        given(chain.filter(any())).willReturn(Mono.delay(RedisValueLookup.LIMIT.plusMillis(500)).then())
                .willReturn(Mono.error(upstreamError));

        MockServerWebExchange slow = exchangeWithToken("/api/v1/portfolios", USER_ID, "USER");
        filter.filter(slow, chain).block(Duration.ofSeconds(5));
        assertThat(slow.getResponse().getStatusCode()).isNull();

        MockServerWebExchange failed = exchangeWithToken("/api/v1/portfolios", USER_ID, "USER");
        assertThatThrownBy(() -> filter.filter(failed, chain).block()).isSameAs(upstreamError);
        assertThat(failed.getResponse().getStatusCode()).isNull();
    }

    @Test
    @DisplayName("저장된 로그아웃 시각이 숫자가 아니면 전처럼 오류로 끝나고 넘기지 않는다")
    void nonNumericLogoutMarkerStaysAnError() {
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(USER_ID))).willReturn(Mono.just("not-a-number"));

        assertThatThrownBy(() -> filter.filter(exchangeWithToken("/api/v1/portfolios", USER_ID, "USER"), chain).block())
                .isInstanceOf(NumberFormatException.class);
        verify(chain, never()).filter(any());
    }

    private void assertLookupFailed(final MockServerWebExchange exchange, final GatewayFilterChain chain) {
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.SERVICE_UNAVAILABLE);
        assertThat(exchange.getResponse().getHeaders().get(HttpHeaders.RETRY_AFTER)).containsExactly("2");
        assertThat(exchange.getResponse().getHeaders().getContentType()).isEqualTo(MediaType.APPLICATION_PROBLEM_JSON);
        verify(chain, never()).filter(any());
        assertThat(exchange.getResponse().getBodyAsString().block()).contains("\"code\":\"COMMON503\"").doesNotContainIgnoringCase("redis");
    }

    private HttpHeaders forwardedHeaders(final GatewayFilterChain chain) {
        ArgumentCaptor<ServerWebExchange> forwarded = ArgumentCaptor.forClass(ServerWebExchange.class);
        verify(chain).filter(forwarded.capture());
        return forwarded.getValue().getRequest().getHeaders();
    }

    private void assertNoUserHeaders(final HttpHeaders headers) {
        assertThat(headers.keySet()).noneMatch(name -> name.toLowerCase().startsWith("x-user-"));
    }

    private MockServerWebExchange rawExchangeWithToken(final String path, final String userId, final String role) {
        String token = JwtUtils.generateToken(userId, role);
        return MockServerWebExchange.from(MockServerHttpRequest.method(HttpMethod.GET, URI.create(path))
                .header("Authorization", "Bearer " + token).build());
    }

    private void assertRoutesToInvest(final MockServerWebExchange exchange) {
        assertThat(INVEST_ROUTE.matches(exchange.getRequest().getPath().pathWithinApplication()))
                .as(exchange.getRequest().getURI().getRawPath()).isTrue();
    }

    private MockServerWebExchange exchangeWithToken(final String path, final String userId, final String role) {
        String token = JwtUtils.generateToken(userId, role);
        return MockServerWebExchange.from(MockServerHttpRequest.get(path).header("Authorization", "Bearer " + token).build());
    }

    private void stubNoLogout(final String userId) {
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(valueOperations);
        given(valueOperations.get(AuthConstants.logoutKey(userId))).willReturn(Mono.empty());
    }

    private GatewayFilterChain passingChain(final String userId) {
        stubNoLogout(userId);
        GatewayFilterChain chain = mock(GatewayFilterChain.class);
        given(chain.filter(any())).willReturn(Mono.empty());
        return chain;
    }

    private void assertForbidden(final MockServerWebExchange exchange, final GatewayFilterChain chain) {
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.FORBIDDEN);
        verify(chain, never()).filter(any());
        String body = exchange.getResponse().getBodyAsString().block();
        assertThat(body != null && body.contains("\"code\":\"COMMON403\"") && body.contains("\"status\":403")).as(body).isTrue();
    }

    private void assertNotFound(final MockServerWebExchange exchange, final GatewayFilterChain chain) {
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        verify(chain, never()).filter(any());
        String body = exchange.getResponse().getBodyAsString().block();
        assertThat(body != null && body.contains("\"code\":\"COMMON404\"") && body.contains("\"status\":404")).as(body).isTrue();
    }

    private MockServerWebExchange buildExchange(final String token) {
        MockServerHttpRequest request = MockServerHttpRequest
                .get("/api/v1/portfolios")
                .header("Authorization", "Bearer " + token)
                .build();
        return MockServerWebExchange.from(request);
    }
}
