package com.zemnnni.gateway;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.classic.spi.ThrowableProxyUtil;
import ch.qos.logback.core.AppenderBase;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.slf4j.LoggerFactory;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.IOException;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.BooleanSupplier;
import java.util.function.Supplier;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRouteTest
 * @작성일 : 2026-12-31
 * @설명 : 게이트웨이를 실제 Redis 클라이언트로 띄우고 가짜 Redis에 키를 두어, 개인 API 키로 온 요청이 허락된 경로에만 키 주인으로
 *        닿는지, 나머지는 서비스에 닿지 않는지, 키를 로그에 남기지 않는지 검증 (T-159b)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class ApiKeyRouteTest {

    private static final String OWNER = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String OTHER = "01KQZ4V8T9W2X3Y4Z5A6B7C8DB";
    private static final String SEND = "/api/v1/notify/send";
    private static final String KEYS = "/api/v1/users/me/api-keys";
    /* docs/reference/open-api.md의 curl 예시와 같은 본문 */
    private static final String DOCUMENTED_BODY = "{\"title\": \"백업이 끝났다\", \"body\": \"파일 12개\", \"dedupeKey\": \"backup:2026-12-30\"}";
    private static final String ALPHABET = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz";
    private static final SecureRandom RANDOM = new SecureRandom();
    private static final AtomicInteger SEQUENCE = new AtomicInteger();

    private static final FakeRedis REDIS = new FakeRedis();
    private static final List<Received> RECEIVED = new CopyOnWriteArrayList<>();

    private record Received(String method, String uri, List<String> userIds, List<String> roles, List<String> authMethods,
                            List<String> apiKeyIds, List<String> apiKeys, List<String> tokenTimes, String body) {
    }

    /* auth 말고 모든 서비스를 대신한다. 받은 것을 적고, 알림 보내기에는 201로 답한다 */
    private static final DisposableServer SERVICES = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> request.receive().aggregate().asString(StandardCharsets.UTF_8).defaultIfEmpty("").flatMap(body -> {
                var headers = request.requestHeaders();
                List<String> times = new ArrayList<>(headers.getAll("X-User-Token-Iat"));
                times.addAll(headers.getAll("X-User-Token-Exp"));
                RECEIVED.add(new Received(request.method().name(), request.uri(), headers.getAll("X-User-Id"), headers.getAll("X-User-Role"),
                        headers.getAll("X-Auth-Method"), headers.getAll("X-Api-Key-Id"), headers.getAll("X-Api-Key"), times, body));
                boolean send = "POST".equals(request.method().name()) && SEND.equals(request.uri());
                return response.status(send ? 201 : 200).header("Content-Type", "application/json")
                        .sendString(Mono.just("{\"success\":true}")).then();
            })).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) throws IOException {
        REDIS.start();
        registry.add("REDIS_HOST", () -> "127.0.0.1");
        registry.add("REDIS_PORT", REDIS::port);
        for (String service : List.of("BLOG", "NOTIFY", "PLAN", "INVEST", "YUUNNMY", "PORTFOLIO")) {
            registry.add(service + "_SERVICE_URL", () -> "http://localhost:" + SERVICES.port());
        }
        int closedPort;
        try (ServerSocket probe = new ServerSocket(0)) {
            closedPort = probe.getLocalPort();
        }
        registry.add("AUTH_SERVICE_URL", () -> "http://localhost:" + closedPort);
    }

    @LocalServerPort
    private int port;

    private String key;
    private String keyId;
    /* 시험마다 다른 주소와 키 id를 써서 요청 수가 섞이지 않게 한다 */
    private String client;

    @BeforeEach
    void setUp() throws Exception {
        REDIS.start();
        REDIS.refuseSets(false);
        RECEIVED.clear();
        int sequence = SEQUENCE.incrementAndGet();
        client = "198.51.100." + sequence;
        keyId = String.format("01KQZ4V8T9W2X3Y4Z5A6B7%04d", sequence);
        key = newKey();
        put(key, OWNER, keyId, "notify:send");
        await(() -> status(request("GET", "/api/v1/notify/rooms", "Authorization: Bearer " + JwtUtils.generateToken(OTHER, "USER"))) == 200);
        RECEIVED.clear();
    }

    @AfterAll
    static void stopServers() {
        REDIS.stop();
        SERVICES.disposeNow();
    }

    @Test
    @DisplayName("맞는 키로 문서의 예시대로 보내면 201이고, 키 주인·api-key·키 id만 붙고 키와 역할, 토큰 시각은 닿지 않는다")
    void allowedRequestReachesServiceAsOwner() {
        assertThat(status(sendWith(key))).isEqualTo(201);

        assertThat(RECEIVED).containsExactly(new Received("POST", SEND, List.of(OWNER), List.of(), List.of("api-key"), List.of(keyId),
                List.of(), List.of(), DOCUMENTED_BODY));
    }

    @ParameterizedTest
    @CsvSource({"GET," + SEND, "PUT," + SEND, "DELETE," + SEND, "OPTIONS," + SEND, "POST," + SEND + "/", "POST," + SEND + "/x",
            "GET,/api/v1/notify/rooms", "GET,/api/v1/notify/stream", "GET,/notify/health",
            "GET," + KEYS, "POST," + KEYS, "DELETE," + KEYS + "/01KQZ4V8T9W2X3Y4Z5A6B7C8DD", "GET," + KEYS + "/scopes",
            "POST,/api/v1/auth/login", "POST,/api/v1/auth/logout", "GET,/api/v1/plan/calendars", "GET,/api/v1/invest/dashboard",
            "GET,/api/v1/yuunnmy/records", "GET,/api/v1/portfolios/me", "GET,/api/v1/blog/posts", "GET,/api/v1/codes"})
    @DisplayName("맞는 키라도 표에 없는 방식과 경로는 공개 경로까지 모두 403(COMMON403)이고 닿지 않는다")
    void otherPathsAreForbidden(final String method, final String path) {
        String response = request(method, path, "X-Api-Key: " + key);

        assertThat(status(response)).as(method + " " + path).isEqualTo(403);
        assertThat(response).contains("\"code\":\"COMMON403\"");
        assertThat(RECEIVED).isEmpty();
    }

    @ParameterizedTest
    @ValueSource(strings = {SEND + ";x=1", "/api/v1/notify;x=1/send", "/api/v1/notify%2Fsend", "/api/v1/notify//send", "//api/v1/notify/send",
            "/api/v1/notify/rooms/../send", "/api/v1/notify/./send", "/api/v1/notify/%2e%2e/notify/send", SEND + "%00", SEND + "%20",
            "/API/v1/notify/send", "/api/v1/notify/SEND", "/api/v1/blog/..%2Fnotify/send", "/api/v1/notify%5Csend"})
    @DisplayName("받지 않는 모양과 비슷한 경로로는 맞는 키라도 닿지 않는다")
    void pathVariantsNeverReachService(final String path) {
        assertThat(status(request("POST", path, "X-Api-Key: " + key))).as(path).isIn(400, 403, 404);

        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("scope가 없는 키와 다른 scope의 키는 403이다")
    void keyWithoutScopeIsForbidden() {
        String none = newKey();
        put(none, OWNER, keyId);
        String other = newKey();
        put(other, OWNER, keyId, "notify:sendx", "NOTIFY:SEND");

        assertThat(status(sendWith(none))).isEqualTo(403);
        assertThat(status(sendWith(other))).isEqualTo(403);
        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("모르는 키, 끊긴 키, 빈 값, 모양이 틀린 키는 모두 같은 401이다")
    void unusableKeysGetTheSameAnswer() {
        assertThat(status(sendWith(key))).isEqualTo(201);
        RECEIVED.clear();
        REDIS.remove(AuthConstants.apiKeyKey(hash(key)));
        List<String> answers = new ArrayList<>();
        for (String unusable : List.of(newKey(), key, "", key.substring(0, 46), key + "0", "abc_" + key.substring(4),
                key.substring(0, 20) + "-" + key.substring(21), key + ", " + key)) {
            String response = sendWith(unusable);
            assertThat(status(response)).isEqualTo(401);
            answers.add(response.replaceAll("(?i)(traceId\":\"|X-Trace-Id: )[^\"\r]*", "$1"));
        }

        assertThat(answers).allMatch(answers.get(0)::equals);
        assertThat(answers.get(0)).contains("\"code\":\"COMMON401\"");
        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("밖에서 대소문자를 바꿔 여러 번 보낸 식별 헤더는 게이트웨이의 값 하나로 바뀌거나 지워진다")
    void forgedHeadersAreReplaced() {
        String[] forged = {"x-user-id: " + OTHER, "X-USER-ID: " + OTHER, "X-User-Role: ADMIN", "x-auth-method: token", "X-AUTH-METHOD: x",
                "x-api-key-id: forged", "X-API-KEY-ID: forged2", "X-User-Token-Iat: 1", "x-user-token-exp: 9999999999"};

        assertThat(status(request("POST", SEND, with(forged, "x-API-key: " + key)))).isEqualTo(201);
        assertThat(status(request("GET", "/api/v1/notify/rooms", with(forged, "Authorization: Bearer " + JwtUtils.generateToken(OWNER, "USER"))))).isEqualTo(200);
        assertThat(status(request("GET", "/notify/health", forged))).isEqualTo(200);

        assertThat(RECEIVED.get(0)).isEqualTo(new Received("POST", SEND, List.of(OWNER), List.of(), List.of("api-key"), List.of(keyId),
                List.of(), List.of(), ""));
        assertThat(RECEIVED.get(1).userIds()).containsExactly(OWNER);
        assertThat(RECEIVED.get(1).roles()).containsExactly("USER");
        assertThat(RECEIVED.get(2).userIds()).isEmpty();
        assertThat(RECEIVED.subList(1, 3)).allSatisfy(received -> {
            assertThat(received.authMethods()).isEmpty();
            assertThat(received.apiKeyIds()).isEmpty();
        });
    }

    @Test
    @DisplayName("Connection 헤더에 이름을 적어도 게이트웨이가 붙인 식별 헤더를 떼어 내지 못한다")
    void connectionHeaderCannotStripIdentity() {
        String names = "Connection: X-User-Id, X-Auth-Method, X-Api-Key-Id, X-Api-Key";

        assertThat(status(request("POST", SEND, names, "X-Api-Key: " + key))).isEqualTo(201);

        assertThat(RECEIVED).containsExactly(new Received("POST", SEND, List.of(OWNER), List.of(), List.of("api-key"), List.of(keyId),
                List.of(), List.of(), ""));
    }

    @Test
    @DisplayName("Authorization과 함께 오거나 키 헤더가 여러 번 오면 400(COMMON400)이다")
    void ambiguousCredentialsAreRejected() {
        String token = "Authorization: Bearer " + JwtUtils.generateToken(OWNER, "USER");
        for (String[] headers : List.of(new String[]{"X-Api-Key: " + key, token}, new String[]{"X-Api-Key: " + key, "authorization: Basic eDp5"},
                new String[]{"X-Api-Key: " + key, "Authorization:"}, new String[]{"X-Api-Key: " + key, "x-api-key: " + key},
                new String[]{"X-Api-Key: ", "X-Api-Key: " + key})) {
            String response = request("POST", SEND, headers);
            assertThat(status(response)).isEqualTo(400);
            assertThat(response).contains("\"code\":\"COMMON400\"");
        }
        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("쿼리로 온 키는 보지 않는다(401)")
    void keyInQueryIsIgnored() {
        for (String name : List.of("X-Api-Key", "apiKey", "api_key")) {
            assertThat(status(request("POST", SEND + "?" + name + "=" + key))).isEqualTo(401);
        }
        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("Redis가 꺼지면 503과 Retry-After이고, 돌아오면 다시 통한다")
    void redisOutageIsUnavailable() {
        REDIS.stop();
        String response = sendWith(key);
        assertThat(status(response)).isEqualTo(503);
        assertThat(response).contains("Retry-After: 2").contains("\"code\":\"COMMON503\"");
        assertThat(RECEIVED).isEmpty();

        REDIS.start();
        await(() -> status(sendWith(key)) == 201);
    }

    @Test
    @DisplayName("Redis의 값을 읽을 수 없으면 503이다")
    void unreadableValueIsUnavailable() {
        for (String broken : List.of("x", "null", "{}", "{\"userId\":\"\",\"keyId\":\"k\",\"scopes\":[\"notify:send\"]}", "{\"userId\":\"u\",\"keyId\":\"k\"}")) {
            REDIS.put(AuthConstants.apiKeyKey(hash(key)), broken);
            assertThat(status(sendWith(key))).as(broken).isEqualTo(503);
        }
        assertThat(RECEIVED).isEmpty();
    }

    @Test
    @DisplayName("키가 통하면 쓴 시각을 하루 TTL로 적고 1분에 한 번만 쓴다. 거절된 요청은 적지 않는다")
    void usedTimeIsWrittenOncePerMinute() throws Exception {
        String usedKey = AuthConstants.apiKeyUsedKey(keyId);
        request("GET", KEYS, "X-Api-Key: " + key);
        long before = System.currentTimeMillis();
        int writes = REDIS.sets();
        for (int i = 0; i < 5; i++) {
            assertThat(status(sendWith(key))).isEqualTo(201);
        }

        await(() -> REDIS.value(usedKey) != null);
        Thread.sleep(300);
        assertThat(REDIS.sets()).isEqualTo(writes + 1);
        assertThat(Long.parseLong(REDIS.value(usedKey))).isBetween(before, System.currentTimeMillis());
        assertThat(REDIS.expirySeconds(usedKey)).isEqualTo("86400");
    }

    @Test
    @DisplayName("쓴 시각을 적지 못해도 요청은 지나간다")
    void failedUsedTimeDoesNotStopRequest() {
        REDIS.refuseSets(true);
        int writes = REDIS.sets();

        assertThat(status(sendWith(key))).isEqualTo(201);

        await(() -> REDIS.sets() > writes);
        assertThat(REDIS.value(AuthConstants.apiKeyUsedKey(keyId))).isNull();
    }

    @Test
    @DisplayName("키의 한도를 넘으면 429(GATEWAY429)와 Retry-After이고, 다른 키는 그대로 통한다")
    void keyLimit() {
        String limited = untilLimited(() -> sendWith(key), 201, 60);

        assertThat(limited).contains("Retry-After: 1").contains("\"code\":\"GATEWAY429\"");
        String second = newKey();
        put(second, OWNER, keyId + "B", "notify:send");
        assertThat(status(sendWith(second))).isEqualTo(201);
    }

    @Test
    @DisplayName("틀린 키의 한도를 넘으면 429이고, 같은 주소의 맞는 키와 로그인 묶음의 한도는 그대로다")
    void rejectedKeyLimitIsSeparate() {
        String limited = untilLimited(() -> sendWith("wrong"), 401, 20);

        assertThat(limited).contains("Retry-After: ").contains("\"code\":\"GATEWAY429\"");
        assertThat(status(sendWith(key))).isEqualTo(201);
        /* auth가 꺼져 있어 한도 안의 로그인은 500이다 */
        assertThat(untilLimited(() -> request("POST", "/api/v1/auth/login"), 500, 10)).contains("GATEWAY429");
    }

    @Test
    @DisplayName("게이트웨이가 내는 401·404·5xx에는 보낸 주소와 쿼리가 없고 status·title·code는 그대로다")
    void ownErrorsDoNotEchoAddress() {
        String segment = newKey();
        String query = newKey();
        String suffix = segment + "?v=" + query;
        String[][] cases = {{"/api/v1/notify/" + suffix, "401", "Unauthorized", "COMMON401"}, {"/no-such-route/" + suffix, "404", "Not Found", "COMMON404"},
                {"/api/v1/users/icon-files/" + suffix, "500", "Internal Server Error", "COMMON500"}};
        for (String[] expected : cases) {
            String response = request("GET", expected[0]);
            assertThat(status(response)).isEqualTo(Integer.parseInt(expected[1]));
            assertThat(response).contains("\"status\":" + expected[1], "\"title\":\"" + expected[2] + "\"", "\"code\":\"" + expected[3] + "\"", "\"traceId\":")
                    .doesNotContain(segment, query, "instance", "/api/v1", "no-such-route");
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {"INFO", "DEBUG"})
    @DisplayName("키를 로그에 남기지 않는다")
    void keyIsNotLogged(final String level) {
        Logger root = (Logger) LoggerFactory.getLogger(Logger.ROOT_LOGGER_NAME);
        List<String> lines = new CopyOnWriteArrayList<>();
        AppenderBase<ILoggingEvent> appender = new AppenderBase<>() {
            @Override
            protected void append(final ILoggingEvent event) {
                lines.add(event.getLevel() + " " + event.getLoggerName() + " " + event.getFormattedMessage()
                        + (event.getThrowableProxy() == null ? "" : ThrowableProxyUtil.asString(event.getThrowableProxy())));
            }
        };
        Level before = root.getLevel();
        String unknown = newKey();
        String dotted = key.substring(0, 16) + "." + key.substring(16, 32) + "." + key.substring(32);
        appender.start();
        root.addAppender(appender);
        root.setLevel(Level.toLevel(level));
        try {
            assertThat(status(sendWith(key))).isEqualTo(201);
            assertThat(status(sendWith(unknown))).isEqualTo(401);
            for (String broken : List.of(key.substring(0, 30), key + "0", dotted, "Bearer " + key)) {
                assertThat(status(sendWith(broken))).isEqualTo(401);
            }
            request("GET", "/api/v1/notify/rooms", "Authorization: Bearer " + key);
            for (String misplaced : List.of(key, key.substring(0, 18), dotted, key.replaceFirst("_", "%5F"))) {
                request("GET", "/api/v1/notify/" + misplaced);
                request("GET", "/api/v1/notify/rooms?key=" + misplaced);
                request("GET", "/no-such-route/" + misplaced + "?key=" + misplaced);
                request("GET", "/api/v1/users/icon-files/" + misplaced + "?key=" + misplaced);
                request("GET", "/api/v1/notify/;" + misplaced);
                request("GET", "/api/v1/notify/" + misplaced, "X-Api-Key: " + key);
            }
            REDIS.remove(AuthConstants.apiKeyKey(hash(key)));
            assertThat(status(sendWith(key))).isEqualTo(401);
            REDIS.stop();
            assertThat(status(sendWith(key))).isEqualTo(503);
        } finally {
            root.setLevel(before);
            root.detachAppender(appender);
        }

        List<String> secrets = new ArrayList<>(List.of(hash(key), hash(unknown)));
        for (String raw : List.of(key, unknown, dotted)) {
            for (int start = 8; start + 8 <= raw.length(); start++) {
                secrets.add(raw.substring(start, start + 8));
            }
        }
        List<String> leaks = lines.stream().filter(line -> secrets.stream().anyMatch(line::contains)).toList();
        assertThat(leaks).isEmpty();
        assertThat(lines).anyMatch(line -> line.contains("keyId=" + keyId));
    }

    private String untilLimited(final Supplier<String> call, final int expected, final int limit) {
        /* 시험이 도는 동안에도 버킷이 다시 차므로 꼭 한도 다음 번에 막히지는 않는다. 정확한 수는 ApiKeyAuthenticatorTest가 본다 */
        for (int passed = 0; passed <= limit * 3; passed++) {
            String response = call.get();
            if (status(response) == 429) {
                assertThat(passed).isGreaterThanOrEqualTo(limit);
                return response;
            }
            assertThat(status(response)).isEqualTo(expected);
        }
        throw new AssertionError("한도에 걸리지 않음");
    }

    private String sendWith(final String apiKey) {
        return exchange("POST", SEND, DOCUMENTED_BODY, "X-Api-Key: " + apiKey, "Content-Type: application/json");
    }

    private String request(final String method, final String path, final String... headerLines) {
        return exchange(method, path, "", headerLines);
    }

    /* 주소와 헤더 줄이 고쳐지지 않게 소켓에 그대로 쓴다. 응답 전체를 돌려준다 */
    private String exchange(final String method, final String path, final String body, final String... headerLines) {
        byte[] content = body.getBytes(StandardCharsets.UTF_8);
        StringBuilder head = new StringBuilder(method + " " + path + " HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\nX-Real-Ip: " + client + "\r\n");
        for (String line : headerLines) {
            head.append(line).append("\r\n");
        }
        head.append("Content-Length: ").append(content.length).append("\r\n\r\n");
        try (Socket socket = new Socket("localhost", port)) {
            socket.setSoTimeout(10_000);
            socket.getOutputStream().write(head.toString().getBytes(StandardCharsets.US_ASCII));
            socket.getOutputStream().write(content);
            socket.getOutputStream().flush();
            return new String(socket.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }

    private static int status(final String response) {
        return Integer.parseInt(response.substring(9, 12));
    }

    private static String[] with(final String[] lines, final String line) {
        List<String> all = new ArrayList<>(List.of(lines));
        all.add(line);
        return all.toArray(String[]::new);
    }

    private static void put(final String rawKey, final String userId, final String id, final String... scopes) {
        String scopeList = scopes.length == 0 ? "" : "\"" + String.join("\",\"", scopes) + "\"";
        REDIS.put(AuthConstants.apiKeyKey(hash(rawKey)), "{\"userId\":\"" + userId + "\",\"keyId\":\"" + id + "\",\"scopes\":[" + scopeList + "]}");
    }

    private static String newKey() {
        StringBuilder raw = new StringBuilder("mwk_");
        for (int i = 0; i < 43; i++) {
            raw.append(ALPHABET.charAt(RANDOM.nextInt(ALPHABET.length())));
        }
        return raw.toString();
    }

    private static String hash(final String raw) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(raw.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void await(final BooleanSupplier condition) {
        long deadline = System.nanoTime() + Duration.ofSeconds(8).toNanos();
        while (!condition.getAsBoolean()) {
            assertThat(System.nanoTime()).as("8초 안에 끝나야 한다").isLessThan(deadline);
            try {
                Thread.sleep(50);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                throw new IllegalStateException(e);
            }
        }
    }
}
