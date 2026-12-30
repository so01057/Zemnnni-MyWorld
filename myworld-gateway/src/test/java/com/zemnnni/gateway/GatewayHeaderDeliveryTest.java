package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.gateway.filter.HeaderSanitizerFilter;
import io.jsonwebtoken.Claims;
import io.netty.handler.codec.http.HttpHeaders;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.EnumSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.web.reactive.socket.WebSocketMessage;
import org.springframework.web.reactive.socket.client.ReactorNettyWebSocketClient;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.IOException;
import java.io.InputStream;
import java.net.Socket;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.startsWith;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayHeaderDeliveryTest
 * @작성일 : 2026-12-31
 * @설명 : 게이트웨이를 실제로 띄워, 가짜 서비스가 받은 헤더로 게이트웨이가 붙인 헤더가 모두 닿는지, 밖에서 보낸 식별 헤더는 버려지는지,
 *        이어 쓰는 연결, 청크 올리기, upgrade가 그대로 되는지 검증 (T-159i)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class GatewayHeaderDeliveryTest {

    private static final String USER = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String OTHER = "01KQZ4V8T9W2X3Y4Z5A6B7C8DB";
    private static final String BODY = "{\"upTo\":\"1\"}";
    private static final List<String> IDENTITY_NAMES = List.of("x-user-id", "x-user-role", "x-user-token-iat", "x-user-token-exp");
    private static final List<String> API_KEY_NAMES = List.of("x-auth-method", "x-api-key-id");
    private static final String API_KEY = "mwk_" + "a".repeat(43);
    private static final String API_KEY_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8DD";

    private static final List<Map<String, List<String>>> RECEIVED = new CopyOnWriteArrayList<>();
    private static final List<String> RECEIVED_BODIES = new CopyOnWriteArrayList<>();

    /* 가짜 서비스: 받은 헤더를 모두 적어 둔다. /socket으로 끝나면 WebSocket으로 받은 말을 돌려준다 */
    private static final DisposableServer SERVICE_STUB = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> {
                RECEIVED.add(copy(request.requestHeaders()));
                if (request.uri().endsWith("/socket")) {
                    return response.sendWebsocket((in, out) -> out.sendString(in.receive().asString()));
                }
                return request.receive().aggregate().asString().defaultIfEmpty("")
                        .flatMap(body -> {
                            RECEIVED_BODIES.add(body);
                            return response.header("Content-Length", "2").sendString(Mono.just("ok")).then();
                        });
            }).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("NOTIFY_SERVICE_URL", () -> "http://localhost:" + SERVICE_STUB.port());
    }

    @AfterAll
    static void stopStub() {
        SERVICE_STUB.disposeNow();
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private String token;

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
        given(values.get(startsWith("auth:apikey:"))).willReturn(Mono.just(
                "{\"userId\":\"" + USER + "\",\"keyId\":\"" + API_KEY_ID + "\",\"scopes\":[\"notify:send\"]}"));
        given(values.set(anyString(), anyString(), any(Duration.class))).willReturn(Mono.just(true));
        RECEIVED.clear();
        RECEIVED_BODIES.clear();
        token = JwtUtils.generateToken(USER, "USER");
    }

    /* Connection 헤더를 적는 여러 꼴 */
    enum ConnectionStyle {
        ONE_LINE {
            @Override
            List<String> lines(final Collection<String> options) {
                return List.of("Connection: " + String.join(", ", options));
            }
        },
        UPPER_CASE_WITHOUT_SPACES {
            @Override
            List<String> lines(final Collection<String> options) {
                return List.of("CONNECTION: " + String.join(",", options).toUpperCase(Locale.ROOT));
            }
        },
        MANY_LINES {
            @Override
            List<String> lines(final Collection<String> options) {
                return options.stream().map(option -> "connection: " + option).toList();
            }
        };

        abstract List<String> lines(Collection<String> options);
    }

    @ParameterizedTest
    @EnumSource(ConnectionStyle.class)
    @DisplayName("로그인한 요청에 게이트웨이가 붙인 헤더와 본문이 모두 서비스에 닿는다")
    void addedHeadersReachService(final ConnectionStyle style) throws IOException {
        assertThat(post(List.of("Connection: keep-alive"))).startsWith("HTTP/1.1 200");
        Map<String, List<String>> expected = RECEIVED.get(0);
        assertThat(expected.keySet()).containsAll(IDENTITY_NAMES)
                .contains("x-trace-id", "x-forwarded-for", "x-forwarded-proto", "x-forwarded-host", "x-forwarded-port");

        List<String> options = new ArrayList<>(List.of("keep-alive"));
        options.addAll(expected.keySet());
        assertThat(post(style.lines(options))).startsWith("HTTP/1.1 200");

        assertThat(RECEIVED).hasSize(2);
        assertThat(RECEIVED.get(1)).isEqualTo(expected);
        assertThat(RECEIVED_BODIES).containsExactly(BODY, BODY);
    }

    @ParameterizedTest
    @EnumSource(ConnectionStyle.class)
    @DisplayName("개인 API 키로 온 요청에 게이트웨이가 붙인 헤더가 모두 서비스에 닿고, 키는 닿지 않는다")
    void apiKeyHeadersReachService(final ConnectionStyle style) throws IOException {
        assertThat(sendByKey(List.of("Connection: keep-alive"))).startsWith("HTTP/1.1 200");
        Map<String, List<String>> expected = RECEIVED.get(0);
        assertThat(expected)
                .containsEntry("x-user-id", List.of(USER))
                .containsEntry("x-auth-method", List.of("api-key"))
                .containsEntry("x-api-key-id", List.of(API_KEY_ID))
                .doesNotContainKeys("x-api-key", "x-user-role", "x-user-token-iat", "x-user-token-exp");

        List<String> options = new ArrayList<>(List.of("keep-alive", "x-api-key"));
        options.addAll(expected.keySet());
        List<String> outside = new ArrayList<>(style.lines(options));
        outside.addAll(List.of("x-user-id: " + OTHER, "X-AUTH-METHOD: token", "x-auth-method: x", "X-Api-Key-Id: forged"));
        assertThat(sendByKey(outside)).startsWith("HTTP/1.1 200");

        assertThat(RECEIVED).hasSize(2);
        assertThat(RECEIVED.get(1)).isEqualTo(expected);
        assertThat(RECEIVED_BODIES).containsExactly(BODY, BODY);
    }

    @ParameterizedTest
    @ValueSource(strings = {"Close", "Keep-Alive", "Upgrade", "CLOSE", "close"})
    @DisplayName("Connection에는 연결 관리용 이름만 대소문자와 상관없이 남긴다")
    void connectionOptionsAreKeptInAnyCase(final String option) {
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.get("/notify/health").header("Connection", option + ", X-Trace-Id"));
        AtomicReference<List<String>> kept = new AtomicReference<>();

        new HeaderSanitizerFilter().filter(exchange, passed -> {
            kept.set(passed.getRequest().getHeaders().getConnection());
            return Mono.empty();
        }).block();

        assertThat(kept.get()).containsExactly(option);
    }

    @ParameterizedTest
    @EnumSource(ConnectionStyle.class)
    @DisplayName("밖에서 보낸 식별 헤더는 버려지고, 로그인한 요청에는 토큰의 값만 닿는다")
    void outsideIdentityIsDropped(final ConnectionStyle style) throws IOException {
        List<String> outside = new ArrayList<>(style.lines(IDENTITY_NAMES));
        outside.addAll(List.of("x-auth-method: api-key", "X-AUTH-METHOD: x", "X-Api-Key-Id: forged"));
        outside.addAll(List.of("x-user-id: " + OTHER, "X-USER-ID: " + OTHER, "X-User-Role: ADMIN",
                "X-User-Token-Iat: 1", "X-User-Token-Exp: 9999999999"));

        assertThat(post(outside)).startsWith("HTTP/1.1 200");
        assertThat(send("GET /notify/health HTTP/1.1", outside, "")).startsWith("HTTP/1.1 200");

        Claims claims = JwtUtils.parseAndValidateToken(token);
        assertThat(RECEIVED).hasSize(2);
        assertThat(RECEIVED.get(0))
                .containsEntry("x-user-id", List.of(USER))
                .containsEntry("x-user-role", List.of("USER"))
                .containsEntry("x-user-token-iat", List.of(String.valueOf(claims.getIssuedAt().getTime() / 1000L)))
                .containsEntry("x-user-token-exp", List.of(String.valueOf(claims.getExpiration().getTime() / 1000L)));
        assertThat(RECEIVED.get(1)).doesNotContainKeys(IDENTITY_NAMES.toArray(String[]::new));
        assertThat(RECEIVED).allSatisfy(received -> assertThat(received).doesNotContainKeys(API_KEY_NAMES.toArray(String[]::new)));
    }

    @ParameterizedTest
    @EnumSource(ConnectionStyle.class)
    @DisplayName("청크로 올린 8MB 본문이 빠짐없이 서비스에 닿는다")
    void chunkedUploadReachesService(final ConnectionStyle style) throws IOException {
        String chunk = "0123456789abcdef".repeat(4096);
        int chunks = 128;
        String framed = (Integer.toHexString(chunk.length()) + "\r\n" + chunk + "\r\n").repeat(chunks) + "0\r\n\r\n";
        List<String> lines = new ArrayList<>(List.of("Authorization: Bearer " + token, "Content-Type: application/octet-stream",
                "Transfer-Encoding: chunked"));
        lines.addAll(style.lines(List.of("keep-alive", "transfer-encoding")));

        assertThat(send("POST /api/v1/notify/upload HTTP/1.1", lines, framed)).startsWith("HTTP/1.1 200");

        assertThat(RECEIVED_BODIES).hasSize(1);
        assertThat(RECEIVED_BODIES.get(0).equals(chunk.repeat(chunks))).as("받은 본문이 보낸 본문과 같다").isTrue();
        assertThat(RECEIVED.get(0)).containsEntry("x-user-id", List.of(USER));
    }

    @Test
    @DisplayName("keep-alive로 이어 쓰는 연결 하나에서 요청 둘이 차례로 답을 받고, close면 답한 뒤 끊는다")
    void keepAliveAndClose() throws IOException {
        try (Socket socket = open()) {
            write(socket, "GET /notify/health HTTP/1.1", List.of("Connection: keep-alive"), "");
            assertThat(readResponse(socket.getInputStream())).startsWith("HTTP/1.1 200").endsWith("ok");
            write(socket, "GET /notify/health HTTP/1.1", List.of("Connection: close"), "");
            assertThat(readResponse(socket.getInputStream())).startsWith("HTTP/1.1 200").endsWith("ok");
            assertThat(socket.getInputStream().read()).isEqualTo(-1);
        }
        assertThat(RECEIVED).hasSize(2);
    }

    @Test
    @DisplayName("upgrade 요청은 WebSocket으로 이어지고 게이트웨이가 붙인 헤더도 닿는다")
    void upgradeStillWorks() {
        org.springframework.http.HttpHeaders headers = new org.springframework.http.HttpHeaders();
        headers.setBearerAuth(token);
        AtomicReference<String> echoed = new AtomicReference<>();

        new ReactorNettyWebSocketClient().execute(URI.create("ws://localhost:" + port + "/api/v1/notify/socket"), headers,
                session -> session.send(Mono.just(session.textMessage("hello")))
                        .then(session.receive().next().map(WebSocketMessage::getPayloadAsText).doOnNext(echoed::set).then()))
                .block(Duration.ofSeconds(20));

        assertThat(echoed.get()).isEqualTo("hello");
        assertThat(RECEIVED).hasSize(1);
        assertThat(RECEIVED.get(0)).containsEntry("x-user-id", List.of(USER)).containsKeys("x-user-role", "x-trace-id");
    }

    private String post(final List<String> extraLines) throws IOException {
        List<String> lines = new ArrayList<>(List.of("Authorization: Bearer " + token, "X-Trace-Id: delivery-test-1",
                "Content-Type: application/json", "Content-Length: " + BODY.length()));
        lines.addAll(extraLines);
        return send("POST /api/v1/notify/rooms/plan/read HTTP/1.1", lines, BODY);
    }

    private String sendByKey(final List<String> extraLines) throws IOException {
        List<String> lines = new ArrayList<>(List.of("X-Api-Key: " + API_KEY, "X-Trace-Id: delivery-test-1",
                "Content-Type: application/json", "Content-Length: " + BODY.length()));
        lines.addAll(extraLines);
        return send("POST /api/v1/notify/send HTTP/1.1", lines, BODY);
    }

    private String send(final String requestLine, final List<String> lines, final String body) throws IOException {
        try (Socket socket = open()) {
            write(socket, requestLine, lines, body);
            return readResponse(socket.getInputStream());
        }
    }

    private Socket open() throws IOException {
        Socket socket = new Socket("localhost", port);
        socket.setSoTimeout(20_000);
        return socket;
    }

    /* HTTP 클라이언트가 헤더를 고치거나 합치지 않게 소켓에 그대로 쓴다 */
    private void write(final Socket socket, final String requestLine, final List<String> lines, final String body) throws IOException {
        String head = requestLine + "\r\nHost: localhost:" + port + "\r\n" + String.join("\r\n", lines) + "\r\n\r\n";
        socket.getOutputStream().write((head + body).getBytes(StandardCharsets.US_ASCII));
        socket.getOutputStream().flush();
    }

    /* 연결이 이어져 있어도 끝을 알 수 있게 Content-Length만큼만 읽는다 */
    private static String readResponse(final InputStream in) throws IOException {
        StringBuilder head = new StringBuilder();
        while (head.indexOf("\r\n\r\n") < 0) {
            int next = in.read();
            if (next < 0) {
                return head.toString();
            }
            head.append((char) next);
        }
        int length = head.toString().lines().filter(line -> line.toLowerCase(Locale.ROOT).startsWith("content-length:"))
                .mapToInt(line -> Integer.parseInt(line.substring(line.indexOf(':') + 1).trim())).findFirst().orElse(0);
        return head + new String(in.readNBytes(length), StandardCharsets.US_ASCII);
    }

    private static Map<String, List<String>> copy(final HttpHeaders headers) {
        Map<String, List<String>> copied = new TreeMap<>();
        headers.names().forEach(name -> copied.put(name.toLowerCase(Locale.ROOT), List.copyOf(headers.getAll(name))));
        return copied;
    }
}
