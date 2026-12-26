package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.gateway.filter.UpstreamConnectionGuardFilter;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.cloud.gateway.filter.NettyWriteResponseFilter;
import org.springframework.core.annotation.AnnotationAwareOrderComparator;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.IOException;
import java.net.ConnectException;
import java.net.Socket;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Queue;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamConnectionIsolationTest
 * @작성일 : 2026-12-26
 * @설명 : 게이트웨이를 실제로 띄우고 가짜 서비스를 뒤에 두어, 끊긴 요청이 있어도 다른 사용자의 요청은 모두 자기 응답을 받는지 검증 (T-88)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class UpstreamConnectionIsolationTest {

    private static final String USER = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String OTHER_USER = "01KQZ4V8T9W2X3Y4Z5A6B7C8DA";
    private static final int NORMAL_CLIENTS = 8;
    private static final int REQUESTS_PER_CLIENT = 1_300;
    private static final int LEAVING_CLIENTS = 4;
    private static final int MAX_LEAVES_PER_CLIENT = 1_000;
    private static final Duration LIMIT = Duration.ofSeconds(50);
    private static final Set<Integer> OPEN_STREAMS = ConcurrentHashMap.newKeySet();
    private static final AtomicInteger STARTED = new AtomicInteger();

    /* 가짜 서비스: /stream은 끝나지 않는 스트림, 나머지는 받은 표식(X-Mark)을 그대로 돌려준다 */
    private static final DisposableServer SERVICE_STUB = HttpServer.create()
            .host("localhost")
            .port(0)
            .handle((request, response) -> {
                if (!request.uri().endsWith("/stream")) {
                    return response.sendString(Mono.just("mark=" + request.requestHeaders().get("X-Mark")));
                }
                int id = STARTED.incrementAndGet();
                OPEN_STREAMS.add(id);
                return response.sse().sendString(Flux.concat(Mono.just("data: first\n\n"), Flux.never())).then()
                        .doFinally(signal -> OPEN_STREAMS.remove(id));
            })
            .bindNow();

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

    @Autowired
    private List<GlobalFilter> globalFilters;

    @LocalServerPort
    private int port;

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
    }

    @Test
    @DisplayName("연결을 지키는 필터는 NettyWriteResponseFilter 바로 바깥에 있다")
    void guardFilterWrapsTheWriteResponseFilter() {
        List<Class<?>> order = globalFilters.stream()
                .sorted(AnnotationAwareOrderComparator.INSTANCE).<Class<?>>map(Object::getClass).toList();

        assertThat(order).containsSequence(UpstreamConnectionGuardFilter.class, NettyWriteResponseFilter.class);
    }

    @Test
    @DisplayName("끊긴 요청이 있어도 다른 사용자의 요청은 모두 자기 응답을 받는다")
    void otherRequestsReceiveTheirOwnResponses() throws Exception {
        AtomicInteger answered = new AtomicInteger();
        AtomicInteger left = new AtomicInteger();
        AtomicBoolean running = new AtomicBoolean(true);
        Queue<String> failures = new ConcurrentLinkedQueue<>();
        ExecutorService pool = Executors.newFixedThreadPool(NORMAL_CLIENTS + LEAVING_CLIENTS);

        try {
            List<Future<?>> normal = new ArrayList<>();
            for (int client = 0; client < NORMAL_CLIENTS; client++) {
                int number = client;
                normal.add(pool.submit(() -> sendNormalRequests(number, answered, failures)));
            }
            List<Future<?>> leaving = new ArrayList<>();
            for (int client = 0; client < LEAVING_CLIENTS; client++) {
                leaving.add(pool.submit(() -> openAndLeave(running, left)));
            }
            long deadline = System.nanoTime() + LIMIT.toNanos();
            for (Future<?> task : normal) {
                task.get(deadline - System.nanoTime(), TimeUnit.NANOSECONDS);
            }
            running.set(false);
            for (Future<?> task : leaving) {
                task.get(10, TimeUnit.SECONDS);
            }
        } finally {
            running.set(false);
            pool.shutdownNow();
        }

        assertThat(failures).isEmpty();
        assertThat(answered).hasValue(NORMAL_CLIENTS * REQUESTS_PER_CLIENT);
        assertThat(left.get()).isPositive();
        long deadline = System.nanoTime() + Duration.ofSeconds(5).toNanos();
        while (!OPEN_STREAMS.isEmpty() && System.nanoTime() < deadline) {
            Thread.sleep(5);
        }
        assertThat(OPEN_STREAMS).isEmpty();
    }

    private void sendNormalRequests(final int client, final AtomicInteger answered, final Queue<String> failures) {
        HttpClient http = HttpClient.newBuilder().version(HttpClient.Version.HTTP_1_1).build();
        String authorization = bearer(USER);
        for (int i = 0; i < REQUESTS_PER_CLIENT; i++) {
            String mark = client + "-" + i;
            HttpRequest request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + "/api/v1/notify/mark"))
                    .timeout(Duration.ofSeconds(10))
                    .header("Authorization", authorization)
                    .header("X-Mark", mark)
                    .build();
            try {
                HttpResponse<String> response = http.send(request, HttpResponse.BodyHandlers.ofString());
                if (response.statusCode() == 200 && ("mark=" + mark).equals(response.body())) {
                    answered.incrementAndGet();
                } else {
                    failures.add(mark + " -> " + response.statusCode() + " " + response.body());
                }
            } catch (IOException e) {
                failures.add(mark + " -> " + e);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return;
            }
        }
    }

    private Void openAndLeave(final AtomicBoolean running, final AtomicInteger left) throws Exception {
        String authorization = bearer(OTHER_USER);
        for (int i = 0; running.get() && i < MAX_LEAVES_PER_CLIENT; i++) {
            String path = i % 2 == 0 ? "/stream" : "/mark";
            try (Socket socket = new Socket("localhost", port)) {
                String request = "GET /api/v1/notify" + path + " HTTP/1.1\r\n"
                        + "Host: localhost:" + port + "\r\n"
                        + "Authorization: " + authorization + "\r\n"
                        + "X-Mark: leaving\r\n\r\n";
                socket.getOutputStream().write(request.getBytes(StandardCharsets.US_ASCII));
                socket.getOutputStream().flush();
                Thread.sleep(i % 5);
                left.incrementAndGet();
            } catch (ConnectException e) {
                /* 이 PC나 CI가 바빠 연결을 못 받은 때다. 떠나는 요청의 성패는 보지 않는다 */
                Thread.sleep(10);
            }
        }
        return null;
    }

    private static String bearer(final String userId) {
        return "Bearer " + JwtUtils.generateToken(userId, "USER");
    }
}
