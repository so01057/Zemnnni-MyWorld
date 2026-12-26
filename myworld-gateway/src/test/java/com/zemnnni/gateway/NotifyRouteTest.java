package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import io.jsonwebtoken.Claims;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.reactive.server.WebTestClient;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.IOException;
import java.io.OutputStream;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicLong;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : NotifyRouteTest
 * @작성일 : 2026-12-23
 * @설명 : 게이트웨이를 실제로 띄워 notify 라우트가 가짜 notify 서버로 가는지, 토큰 없이는 401인지, 밖에서 보낸 X-User-Id가
 *        토큰의 사용자로 바뀌는지, 인코딩된 경로로 우회되지 않는지, SSE 응답이 모이지 않고 흘러가는지 검증 (T-57d)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class NotifyRouteTest {

    private static final String USER_A = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String USER_B = "01KQZ4V8T9W2X3Y4Z5A6B7C8DB";
    private static final long SSE_GAP_MS = 2000;

    private static final List<String> RECEIVED_PATHS = new CopyOnWriteArrayList<>();
    private static final List<String> RECEIVED_USERS = new CopyOnWriteArrayList<>();
    private static final List<String> RECEIVED_ROLES = new CopyOnWriteArrayList<>();
    private static final List<List<String>> RECEIVED_TOKEN_IATS = new CopyOnWriteArrayList<>();
    private static final List<List<String>> RECEIVED_TOKEN_EXPS = new CopyOnWriteArrayList<>();
    private static final AtomicLong SECOND_EVENT_SENT_AT = new AtomicLong();

    /* 가짜 notify: 받은 경로와 사용자 헤더를 적어 둔다. /stream으로 끝나면 SSE 이벤트 둘을 SSE_GAP_MS 간격으로 보낸다 */
    private static final DisposableServer NOTIFY_STUB = HttpServer.create()
            .host("localhost")
            .port(0)
            .handle((request, response) -> {
                RECEIVED_PATHS.add(request.uri());
                RECEIVED_USERS.add(String.valueOf(request.requestHeaders().get("X-User-Id")));
                RECEIVED_ROLES.add(String.valueOf(request.requestHeaders().get("X-User-Role")));
                RECEIVED_TOKEN_IATS.add(List.copyOf(request.requestHeaders().getAll("X-User-Token-Iat")));
                RECEIVED_TOKEN_EXPS.add(List.copyOf(request.requestHeaders().getAll("X-User-Token-Exp")));
                if (request.uri().endsWith("/stream")) {
                    Flux<String> events = Flux.concat(
                            Mono.just("data: first\n\n"),
                            Mono.delay(Duration.ofMillis(SSE_GAP_MS))
                                    .map(tick -> {
                                        SECOND_EVENT_SENT_AT.set(System.nanoTime());
                                        return "data: second\n\n";
                                    }));
                    return response.sse().sendString(events).then();
                }
                String body = "{\"success\":true}";
                return response.header("Content-Type", "application/json")
                        .header("Content-Length", String.valueOf(body.length()))
                        .sendString(Mono.just(body)).then();
            })
            .bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("NOTIFY_SERVICE_URL", () -> "http://localhost:" + NOTIFY_STUB.port());
    }

    @AfterAll
    static void stopStub() {
        NOTIFY_STUB.disposeNow();
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private WebTestClient client;

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
        RECEIVED_PATHS.clear();
        RECEIVED_USERS.clear();
        RECEIVED_ROLES.clear();
        RECEIVED_TOKEN_IATS.clear();
        RECEIVED_TOKEN_EXPS.clear();
        SECOND_EVENT_SENT_AT.set(0);
        client = WebTestClient.bindToServer().baseUrl("http://localhost:" + port)
                .responseTimeout(Duration.ofSeconds(30)).build();
    }

    private static String bearer(final String userId) {
        return "Bearer " + JwtUtils.generateToken(userId, "USER");
    }

    /* WebTestClient가 경로를 다시 인코딩하지 않게 만든 주소를 그대로 보낸다 */
    private URI raw(final String pathAndQuery) {
        return URI.create("http://localhost:" + port + pathAndQuery);
    }

    @Test
    @DisplayName("/notify/health 는 토큰 없이 notify의 /health로 간다")
    void healthIsPublic() {
        client.get().uri("/notify/health").exchange().expectStatus().isOk();

        assertThat(RECEIVED_PATHS).containsExactly("/health");
    }

    @Test
    @DisplayName("/api/v1/notify/** 는 경로를 그대로 둔 채 notify로 가고 토큰의 사용자를 X-User-Id로 붙인다")
    void apiGoesToNotifyWithTokenUser() {
        client.get().uri("/api/v1/notify/rooms/plan/notifications?limit=5")
                .header("Authorization", bearer(USER_A)).exchange().expectStatus().isOk();

        assertThat(RECEIVED_PATHS).containsExactly("/api/v1/notify/rooms/plan/notifications?limit=5");
        assertThat(RECEIVED_USERS).containsExactly(USER_A);
    }

    @Test
    @DisplayName("허용 목록이 없어 로그인한 사용자 누구나 지나가고 각자 자기 ID가 붙는다")
    void anyLoggedInUserPasses() {
        client.get().uri("/api/v1/notify/rooms").header("Authorization", bearer(USER_A)).exchange().expectStatus().isOk();
        client.get().uri("/api/v1/notify/rooms").header("Authorization", bearer(USER_B)).exchange().expectStatus().isOk();

        assertThat(RECEIVED_USERS).containsExactly(USER_A, USER_B);
    }

    @Test
    @DisplayName("토큰 없이 부르면 401(COMMON401)이고 notify에 닿지 않는다")
    void noTokenIsUnauthorized() {
        client.get().uri("/api/v1/notify/rooms").exchange()
                .expectStatus().isUnauthorized()
                .expectBody().jsonPath("$.code").isEqualTo("COMMON401");

        assertThat(RECEIVED_PATHS).isEmpty();
    }

    @Test
    @DisplayName("밖에서 보낸 X-User-Id와 X-User-Role은 지워지고 토큰의 값으로 채워진다")
    void forgedUserHeadersAreReplacedByTokenUser() {
        client.post().uri("/api/v1/notify/rooms/plan/read")
                .header("Authorization", bearer(USER_A))
                .header("X-User-Id", USER_B)
                .header("X-User-Role", "ADMIN")
                .contentType(MediaType.APPLICATION_JSON)
                .bodyValue("{\"upTo\":\"01KQZ4V8T9W2X3Y4Z5A6B7C8DC\"}")
                .exchange().expectStatus().isOk();

        assertThat(RECEIVED_USERS).containsExactly(USER_A);
        assertThat(RECEIVED_ROLES).containsExactly("USER");
    }

    @Test
    @DisplayName("토큰 없이 X-User-Id만 보내면 401이고 notify에 닿지 않는다")
    void forgedUserHeaderWithoutTokenIsUnauthorized() {
        client.get().uri("/api/v1/notify/rooms").header("X-User-Id", USER_B).exchange()
                .expectStatus().isUnauthorized();

        assertThat(RECEIVED_PATHS).isEmpty();
    }

    @Test
    @DisplayName("토큰의 발급·만료 시각이 초 단위 유닉스 시각으로 notify에 하나씩 닿는다")
    void tokenTimesReachNotify() {
        String token = JwtUtils.generateToken(USER_A, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);

        client.get().uri("/api/v1/notify/rooms").header("Authorization", "Bearer " + token).exchange().expectStatus().isOk();

        assertThat(RECEIVED_TOKEN_IATS).containsExactly(List.of(String.valueOf(claims.getIssuedAt().getTime() / 1000L)));
        assertThat(RECEIVED_TOKEN_EXPS).containsExactly(List.of(String.valueOf(claims.getExpiration().getTime() / 1000L)));
    }

    @Test
    @DisplayName("밖에서 대소문자를 바꿔 여러 번 보낸 발급·만료 시각 헤더는 지워지고 토큰의 값 하나만 notify에 닿는다")
    void forgedTokenTimesAreReplacedByTokenClaims() throws IOException {
        String token = JwtUtils.generateToken(USER_A, "USER");
        Claims claims = JwtUtils.parseAndValidateToken(token);

        String statusLine = sendRaw("GET /api/v1/notify/rooms HTTP/1.1",
                "Authorization: Bearer " + token,
                "x-user-token-iat: 1",
                "X-USER-TOKEN-IAT: 2",
                "X-User-Token-Iat: 3, 4",
                "x-user-token-exp: 9999999999",
                "X-USER-TOKEN-EXP: 9999999998",
                "X-User-Token-Exp: 9999999997");

        assertThat(statusLine).startsWith("HTTP/1.1 200");
        assertThat(RECEIVED_USERS).containsExactly(USER_A);
        assertThat(RECEIVED_TOKEN_IATS).containsExactly(List.of(String.valueOf(claims.getIssuedAt().getTime() / 1000L)));
        assertThat(RECEIVED_TOKEN_EXPS).containsExactly(List.of(String.valueOf(claims.getExpiration().getTime() / 1000L)));
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "Authorization: Bearer not-a-jwt"})
    @DisplayName("공개 경로(/notify/health)에서는 토큰이 없거나 틀려도 밖에서 보낸 사용자·발급·만료 시각 헤더가 notify에 닿지 않는다")
    void forgedTokenTimesNeverReachNotifyOnPublicPath(final String authorizationLine) throws IOException {
        String statusLine = sendRaw("GET /notify/health HTTP/1.1",
                authorizationLine,
                "x-user-id: " + USER_B,
                "x-user-token-iat: 1",
                "X-USER-TOKEN-IAT: 2",
                "x-user-token-exp: 9999999999",
                "X-User-Token-Exp: 9999999998");

        assertThat(statusLine).startsWith("HTTP/1.1 200");
        assertThat(RECEIVED_PATHS).containsExactly("/health");
        assertThat(RECEIVED_USERS).containsExactly("null");
        assertThat(RECEIVED_TOKEN_IATS).containsExactly(List.of());
        assertThat(RECEIVED_TOKEN_EXPS).containsExactly(List.of());
    }

    @Test
    @DisplayName("토큰 없이 발급·만료 시각 헤더만 보내면 401이고 notify에 닿지 않는다")
    void forgedTokenTimesWithoutTokenIsUnauthorized() throws IOException {
        String statusLine = sendRaw("GET /api/v1/notify/stream HTTP/1.1",
                "X-User-Token-Iat: 1",
                "X-User-Token-Exp: 9999999999");

        assertThat(statusLine).startsWith("HTTP/1.1 401");
        assertThat(RECEIVED_PATHS).isEmpty();
    }

    /* HTTP 클라이언트가 같은 이름의 헤더를 합치지 않게 소켓에 요청 줄을 그대로 쓴다. 응답의 첫 줄을 돌려준다 */
    private String sendRaw(final String requestLine, final String... headerLines) throws IOException {
        StringBuilder request = new StringBuilder(requestLine).append("\r\n")
                .append("Host: localhost:").append(port).append("\r\n")
                .append("Connection: close\r\n");
        for (String headerLine : headerLines) {
            if (!headerLine.isEmpty()) {
                request.append(headerLine).append("\r\n");
            }
        }
        request.append("\r\n");
        try (Socket socket = new Socket("localhost", port)) {
            socket.setSoTimeout(30_000);
            OutputStream out = socket.getOutputStream();
            out.write(request.toString().getBytes(StandardCharsets.US_ASCII));
            out.flush();
            String response = new String(socket.getInputStream().readAllBytes(), StandardCharsets.US_ASCII);
            return response.lines().findFirst().orElse("");
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/api/v1/notify",
            "/api/v1/notify/",
            "/api/v1/notify;x=1/rooms",
            "/api/v1;x=1/notify/rooms",
            "/api/v1/notify%2Frooms",
            "/api/v1/notif%79/rooms",
            "/api/v1/%6Eotify/rooms",
            "/api/v1/notify//rooms",
            "//api/v1/notify/rooms",
            "/api/v1/notify/rooms;x=1",
            "/api/v1/notify/health",
            "/notify/health/../../api/v1/notify/rooms",
            "/notify/health%2F..%2F..%2Fapi%2Fv1%2Fnotify%2Frooms",
            "/api/v1/blog/..%2Fnotify/rooms",
            "/api/v1/blog/../notify/rooms",
            "/API/v1/notify/rooms",
            "/api/v1/notify%3Bx=1/rooms"})
    @DisplayName("경로 매개변수(;)·인코딩·// 변형으로 토큰 없이 notify에 닿을 수 없다")
    void encodedPathVariantsNeverReachNotifyWithoutToken(final String path) {
        HttpStatus status = HttpStatus.valueOf(client.get().uri(raw(path)).header("X-User-Id", USER_B).exchange()
                .returnResult(String.class).getStatus().value());

        assertThat(status.is2xxSuccessful()).as(path + " -> " + status).isFalse();
        assertThat(RECEIVED_PATHS).as(path).isEmpty();
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "/api/v1/notify/stream",
            "/api/v1/notify;x=1/stream",
            "/api/v1/notify%2Fstream",
            "/api/v1/notif%79/stream",
            "/api/v1/notify//stream"})
    @DisplayName("주소의 access_token만으로는 notify에 닿지 못한다(라우트에 맞는 변형은 401, 겹친 빗금과 세미콜론은 400, 라우트에 맞지 않는 %2F 변형은 404)")
    void queryTokenIsNotAccepted(final String path) {
        String token = JwtUtils.generateToken(USER_A, "USER");

        HttpStatus status = HttpStatus.valueOf(client.get().uri(raw(path + "?access_token=" + token)).exchange()
                .returnResult(String.class).getStatus().value());

        HttpStatus expected = path.contains("%2F") ? HttpStatus.NOT_FOUND
                : path.contains("//") || path.contains(";") ? HttpStatus.BAD_REQUEST : HttpStatus.UNAUTHORIZED;
        assertThat(status).as(path).isEqualTo(expected);
        assertThat(RECEIVED_PATHS).as(path).isEmpty();
    }

    @Test
    @DisplayName("SSE 응답은 모이지 않고 흘러간다: 첫 이벤트가 둘째 이벤트를 보내기 전에 도착하고, 조용한 동안 연결이 유지된다")
    void sseResponseIsStreamedNotBuffered() {
        AtomicLong firstArrivedAt = new AtomicLong();

        List<String> events = client.get().uri("/api/v1/notify/stream")
                .header("Authorization", bearer(USER_A))
                .accept(MediaType.TEXT_EVENT_STREAM)
                .exchange()
                .expectStatus().isOk()
                .returnResult(String.class).getResponseBody()
                .doOnNext(event -> firstArrivedAt.compareAndSet(0, System.nanoTime()))
                .collectList().block(Duration.ofSeconds(30));

        assertThat(events).containsExactly("first", "second");
        assertThat(firstArrivedAt.get()).isLessThan(SECOND_EVENT_SENT_AT.get());
        assertThat(Duration.ofNanos(SECOND_EVENT_SENT_AT.get() - firstArrivedAt.get()).toMillis())
                .isGreaterThan(SSE_GAP_MS / 2);
    }
}
