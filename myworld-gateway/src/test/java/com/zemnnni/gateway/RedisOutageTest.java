package com.zemnnni.gateway;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.util.JwtUtils;
import io.netty.buffer.ByteBuf;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.BufferedReader;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpRequest.BodyPublishers;
import java.net.http.HttpResponse;
import java.net.http.HttpResponse.BodyHandlers;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.stream.IntStream;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : RedisOutageTest
 * @작성일 : 2026-12-27
 * @설명 : 게이트웨이를 실제 Redis 클라이언트로 띄우고 가짜 Redis를 멈추거나 꺼서, 토큰이 실린 요청이 3초 안에 503으로 끝나는지,
 *        Redis가 돌아오면 저절로 풀리는지, 이미 열린 SSE와 업로드는 끊기지 않는지 검증 (T-111)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@ExtendWith(OutputCaptureExtension.class)
class RedisOutageTest {

    private static final String USER_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String LOGGED_OUT_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8DB";
    private static final String BLOG = "/api/v1/blog/posts";
    private static final String NOTIFY = "/api/v1/notify/rooms";
    private static final String LOGOUT = "/api/v1/auth/logout";
    private static final Duration ANSWER_LIMIT = Duration.ofSeconds(3);
    private static final Duration RECOVERY_LIMIT = Duration.ofSeconds(5);

    private static final FakeRedis REDIS = new FakeRedis();

    /* 모든 서비스를 대신한다. /stream은 0.5초마다 이벤트 10개, /busy는 스스로 503, 나머지는 본문을 다 읽고 바이트 수로 답한다 */
    private static final DisposableServer SERVICES = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> {
                if (request.uri().endsWith("/stream")) {
                    return response.sse().sendString(Flux.interval(Duration.ofMillis(500)).take(10).map(i -> "data: " + i + "\n\n")).then();
                }
                if (request.uri().endsWith("/busy")) {
                    return response.status(503).header("Retry-After", "3").send();
                }
                return request.receive().map(ByteBuf::readableBytes).reduce(0, Integer::sum)
                        .flatMap(total -> response.sendString(Mono.just(String.valueOf(total))).then());
            }).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("REDIS_HOST", () -> "127.0.0.1");
        registry.add("REDIS_PORT", REDIS::port);
        for (String service : List.of("AUTH", "BLOG", "NOTIFY")) {
            registry.add(service + "_SERVICE_URL", () -> "http://localhost:" + SERVICES.port());
        }
    }

    @LocalServerPort
    private int port;

    private final HttpClient client = HttpClient.newBuilder().version(HttpClient.Version.HTTP_1_1).build();

    @BeforeEach
    void redisIsUp() throws Exception {
        REDIS.start();
        REDIS.resume();
        REDIS.delay(0);
        awaitRecovery();
    }

    @AfterAll
    static void stopServers() {
        REDIS.resume();
        REDIS.stop();
        SERVICES.disposeNow();
    }

    @ParameterizedTest
    @ValueSource(strings = {"pause", "stop"})
    @DisplayName("Redis가 멈추거나 꺼지면 토큰이 실린 요청 200개가 3초 안에 503이고, 토큰 없는 공개 경로는 200이며, 돌아오면 저절로 풀린다")
    void answers503AndRecovers(final String outage, final CapturedOutput output) throws Exception {
        breakRedis(outage);

        List<CompletableFuture<Answer>> answers = new ArrayList<>();
        for (int i = 0; i < 200; i++) {
            answers.add(switch (i % 3) {
                case 0 -> send(get(NOTIFY, USER_ID));
                case 1 -> send(get(BLOG, USER_ID));
                default -> send(request(LOGOUT, USER_ID).POST(BodyPublishers.noBody()));
            });
        }
        Answer anonymous = send(get(BLOG, null)).join();

        assertThat(anonymous.status()).isEqualTo(200);
        assertThat(anonymous.took()).isLessThan(Duration.ofSeconds(1));
        for (CompletableFuture<Answer> future : answers) {
            Answer answer = future.join();
            assertThat(answer.status()).isEqualTo(503);
            assertThat(answer.took()).isLessThan(ANSWER_LIMIT);
            assertThat(answer.retryAfter()).containsExactly("2");
            assertThat(answer.body()).contains("\"code\":\"COMMON503\"").doesNotContainIgnoringCase("redis");
        }

        /* 끝난 요청에 늦게 온 Redis 오류까지 지나가게 잠깐 기다린 뒤, 요청마다 경고 한 줄뿐이고 스택이 없는지 본다 */
        Thread.sleep(500);
        assertThat(output.getAll().split("로그아웃 시각을 확인하지 못해", -1)).hasSize(201);
        assertThat(output.getAll()).doesNotContain("onErrorDropped", "QueryTimeoutException: ", "RedisException: ");

        long slowest = answers.stream().mapToLong(future -> future.join().took().toMillis()).max().orElseThrow();
        repairRedis(outage);
        System.out.printf("RedisOutageTest %s: 가장 늦은 503 %d ms, 회복 %d ms%n", outage, slowest, awaitRecovery().toMillis());
        assertThat(send(get(NOTIFY, LOGGED_OUT_ID)).join().status()).isEqualTo(401);
    }

    @Test
    @DisplayName("멈추거나 꺼진 동안의 요청이 명령으로 쌓이지 않는다")
    void commandsDoNotPileUp() throws Exception {
        REDIS.stop();
        assertThat(burst(300)).containsOnly(503);
        int before = REDIS.gets();
        REDIS.start();
        awaitRecovery();
        assertThat(REDIS.gets() - before).isLessThan(100);

        /* 멈춘 줄 모르고 보낸 첫 묶음만 명령이 되고, 뒤의 묶음은 확인하는 명령 하나를 함께 기다린다 */
        REDIS.pause();
        before = REDIS.gets();
        for (int i = 0; i < 4; i++) {
            assertThat(burst(300)).containsOnly(503);
        }
        REDIS.resume();
        awaitRecovery();
        assertThat(REDIS.gets() - before).isLessThan(400);
    }

    @Test
    @DisplayName("Redis가 1.5초 느리면 기다렸다가 지금처럼 200이다")
    void slowRedisStillPasses() {
        REDIS.delay(1500);

        Answer answer = send(get(NOTIFY, USER_ID)).join();

        assertThat(answer.status()).isEqualTo(200);
        assertThat(answer.took()).isGreaterThan(Duration.ofMillis(1400));
    }

    @Test
    @DisplayName("로그아웃된 토큰은 401이고, 뒤 서비스가 낸 503은 그대로 지나간다")
    void loggedOutAndUpstreamAnswersStay() {
        assertThat(send(get(NOTIFY, LOGGED_OUT_ID)).join().status()).isEqualTo(401);

        Answer busy = send(get("/api/v1/notify/busy", USER_ID).header("Origin", "https://plan.zemnnni.com")).join();
        assertThat(busy.status()).isEqualTo(503);
        assertThat(busy.retryAfter()).containsExactly("3");
        assertThat(busy.exposed()).containsExactly("Retry-After");
        assertThat(busy.body()).isEmpty();
    }

    @ParameterizedTest
    @ValueSource(strings = {"pause", "stop"})
    @DisplayName("이미 열린 SSE와 2초 넘는 업로드는 Redis가 멈추거나 꺼져도 끊기지 않는다")
    void openStreamsSurvive(final String outage) throws Exception {
        HttpResponse<InputStream> stream = client.send(get("/api/v1/notify/stream", USER_ID).build(), BodyHandlers.ofInputStream());
        int beforeUpload = REDIS.gets();
        CompletableFuture<Answer> upload = send(request("/api/v1/notify/upload", USER_ID).POST(BodyPublishers.ofInputStream(SlowBody::new)));
        awaitGets(beforeUpload + 1);
        breakRedis(outage);

        try (BufferedReader reader = new BufferedReader(new InputStreamReader(stream.body(), StandardCharsets.UTF_8))) {
            assertThat(reader.lines().filter(line -> line.startsWith("data:")).count()).isEqualTo(10);
        }
        Answer answer = upload.join();
        assertThat(answer.status()).isEqualTo(200);
        assertThat(answer.body()).isEqualTo(String.valueOf(SlowBody.CHUNKS));
        assertThat(answer.took()).isGreaterThan(ANSWER_LIMIT);
        repairRedis(outage);
    }

    private List<Integer> burst(final int count) {
        List<CompletableFuture<Answer>> answers = IntStream.range(0, count).mapToObj(i -> send(get(NOTIFY, USER_ID))).toList();
        return answers.stream().map(future -> future.join().status()).toList();
    }

    private static void breakRedis(final String outage) {
        if ("pause".equals(outage)) {
            REDIS.pause();
        } else {
            REDIS.stop();
        }
    }

    private static void repairRedis(final String outage) {
        if ("pause".equals(outage)) {
            REDIS.resume();
        } else {
            REDIS.start();
        }
    }

    private Duration awaitRecovery() throws InterruptedException {
        REDIS.put(AuthConstants.logoutKey(LOGGED_OUT_ID), String.valueOf(System.currentTimeMillis() + 60_000));
        long started = System.nanoTime();
        while (send(get(NOTIFY, USER_ID)).join().status() != 200) {
            assertThat(Duration.ofNanos(System.nanoTime() - started)).isLessThan(RECOVERY_LIMIT);
            Thread.sleep(50);
        }
        Duration took = Duration.ofNanos(System.nanoTime() - started);
        assertThat(took).isLessThan(RECOVERY_LIMIT);
        return took;
    }

    private static void awaitGets(final int count) throws InterruptedException {
        long deadline = System.nanoTime() + ANSWER_LIMIT.toNanos();
        while (REDIS.gets() < count && System.nanoTime() < deadline) {
            Thread.sleep(10);
        }
        assertThat(REDIS.gets()).isGreaterThanOrEqualTo(count);
        Thread.sleep(200);
    }

    private HttpRequest.Builder request(final String path, final String userId) {
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create("http://localhost:" + port + path)).timeout(Duration.ofSeconds(20));
        return userId == null ? builder : builder.header("Authorization", "Bearer " + JwtUtils.generateToken(userId, "USER"));
    }

    private HttpRequest.Builder get(final String path, final String userId) {
        return request(path, userId).GET();
    }

    private CompletableFuture<Answer> send(final HttpRequest.Builder request) {
        long started = System.nanoTime();
        return client.sendAsync(request.build(), BodyHandlers.ofString()).thenApply(response -> new Answer(response.statusCode(),
                response.body(), response.headers().allValues("Retry-After"),
                response.headers().allValues("Access-Control-Expose-Headers"), Duration.ofNanos(System.nanoTime() - started)));
    }

    private record Answer(int status, String body, List<String> retryAfter, List<String> exposed, Duration took) {
    }

    /* 0.5초에 한 바이트씩 4초 동안 올린다 */
    private static final class SlowBody extends InputStream {

        private static final int CHUNKS = 8;
        private int sent;

        @Override
        public int read() {
            if (sent == CHUNKS) {
                return -1;
            }
            try {
                Thread.sleep(500);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            sent++;
            return 'x';
        }

        @Override
        public int read(final byte[] buffer, final int offset, final int length) {
            int next = read();
            if (next < 0) {
                return -1;
            }
            buffer[offset] = (byte) next;
            return 1;
        }
    }
}
