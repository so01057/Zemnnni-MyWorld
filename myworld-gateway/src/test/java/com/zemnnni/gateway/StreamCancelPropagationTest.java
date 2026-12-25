package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.cloud.gateway.support.ServerWebExchangeUtils;
import org.springframework.context.annotation.Bean;
import org.springframework.core.Ordered;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.core.publisher.Sinks;
import reactor.core.scheduler.Schedulers;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.io.IOException;
import java.io.InputStream;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.BooleanSupplier;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : StreamCancelPropagationTest
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이를 실제로 띄우고 가짜 스트림 서버를 뒤에 두어, 클라이언트가 스트림 요청을 끊으면 뒤 서비스로 간 요청도
 *        정해진 시간 안에 취소되는지 검증 (T-80b). 끊김과 뒤 서비스의 응답 헤더 도착이 겹치는 경우도 본다.
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class StreamCancelPropagationTest {

    private static final String USER = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final Duration CANCEL_LIMIT = Duration.ofSeconds(5);
    private static final Duration HEADER_WAIT = Duration.ofMillis(500);
    private static final int OVERLAP_ROUNDS = 3;

    private static final AtomicInteger STARTED = new AtomicInteger();
    private static final Set<Integer> OPEN_STREAMS = ConcurrentHashMap.newKeySet();

    /* 겹침 테스트 전용: 취소가 지나가는 동안 뒤 서비스의 응답 헤더가 도착하게 만든다 */
    private static final AtomicBoolean HOLD_CANCEL = new AtomicBoolean();
    private static final AtomicInteger HELD = new AtomicInteger();
    private static volatile Sinks.Empty<Void> headerGate = Sinks.empty();

    /* 가짜 스트림 서버: 끝나지 않는 스트림. 열린 스트림은 연결이 끊기면 OPEN_STREAMS에서 빠진다.
       /quiet는 응답 헤더도 보내지 않고, /gated는 headerGate가 열릴 때까지 응답 헤더를 보내지 않는다 */
    private static final DisposableServer STREAM_STUB = HttpServer.create()
            .host("localhost")
            .port(0)
            .handle((request, response) -> {
                String uri = request.uri();
                int id = STARTED.incrementAndGet();
                OPEN_STREAMS.add(id);
                Mono<Void> stream = Mono.defer(() -> response.sse()
                        .sendString(Flux.concat(Mono.just("data: first\n\n"), Flux.never())).then());
                if (uri.endsWith("/quiet")) {
                    stream = Mono.never();
                } else if (uri.endsWith("/gated")) {
                    stream = headerGate.asMono().then(stream);
                }
                return stream.doFinally(signal -> OPEN_STREAMS.remove(id));
            })
            .bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("NOTIFY_SERVICE_URL", () -> "http://localhost:" + STREAM_STUB.port());
    }

    @AfterAll
    static void stopStub() {
        STREAM_STUB.disposeNow();
    }

    @TestConfiguration
    static class HoldCancelConfiguration {

        @Bean
        GlobalFilter holdCancelFilter() {
            return new HoldCancelFilter();
        }
    }

    /* HOLD_CANCEL이 켜져 있을 때만, 취소를 다른 스레드로 넘겨 게이트웨이의 정리 단계와 뒤 서비스 호출 사이에 세워 둔다.
       그 사이 가짜 서버가 응답 헤더를 보내게 하고, 헤더가 게이트웨이에 도착하거나 뒤 스트림이 닫힐 때까지(최대 0.5초)
       기다린 뒤 취소를 마저 보낸다. 실제로는 아주 짧은 틈을 테스트에서 넓힌 것이다 */
    static class HoldCancelFilter implements GlobalFilter, Ordered {

        @Override
        public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
            if (!HOLD_CANCEL.get()) {
                return chain.filter(exchange);
            }
            return chain.filter(exchange)
                    .doOnCancel(() -> {
                        headerGate.tryEmitEmpty();
                        waitUntil(() -> exchange.getAttribute(ServerWebExchangeUtils.CLIENT_RESPONSE_CONN_ATTR) != null
                                || OPEN_STREAMS.isEmpty(), HEADER_WAIT);
                        HELD.incrementAndGet();
                    })
                    .cancelOn(Schedulers.boundedElastic());
        }

        @Override
        public int getOrder() {
            /* 응답을 쓰는 NettyWriteResponseFilter(-1)보다 안쪽, 뒤 서비스를 부르는 NettyRoutingFilter보다 바깥 */
            return 0;
        }
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
        STARTED.set(0);
        OPEN_STREAMS.clear();
        HOLD_CANCEL.set(false);
        HELD.set(0);
        headerGate = Sinks.empty();
    }

    @Test
    @DisplayName("스트림을 받던 클라이언트가 끊으면 뒤 서비스의 스트림이 5초 안에 닫힌다")
    void upstreamStreamClosesWhenClientDisconnectsWhileReading() throws Exception {
        try (Socket socket = openStream("/api/v1/notify/stream")) {
            readUntil(socket.getInputStream(), "data: first");
            assertThat(OPEN_STREAMS).hasSize(1);
        }

        assertThat(waitUntil(OPEN_STREAMS::isEmpty, CANCEL_LIMIT)).as("열린 스트림 " + OPEN_STREAMS.size()).isTrue();
    }

    @Test
    @DisplayName("뒤 서비스가 응답 헤더를 보내기 전에 클라이언트가 끊어도 뒤 요청이 5초 안에 취소된다")
    void upstreamRequestIsCancelledWhenClientDisconnectsBeforeResponseHeaders() throws Exception {
        try (Socket socket = openStream("/api/v1/notify/quiet")) {
            assertThat(waitUntil(() -> STARTED.get() == 1, CANCEL_LIMIT)).isTrue();
            assertThat(socket.isConnected()).isTrue();
        }

        assertThat(waitUntil(OPEN_STREAMS::isEmpty, CANCEL_LIMIT)).as("열린 스트림 " + OPEN_STREAMS.size()).isTrue();
    }

    @Test
    @DisplayName("클라이언트 끊김과 뒤 서비스의 응답 헤더 도착이 겹쳐도 뒤 서비스의 스트림이 남지 않는다")
    void upstreamStreamClosesWhenDisconnectOverlapsResponseHeaders() throws Exception {
        HOLD_CANCEL.set(true);

        for (int round = 1; round <= OVERLAP_ROUNDS; round++) {
            headerGate = Sinks.empty();
            int expected = round;

            try (Socket socket = openStream("/api/v1/notify/gated")) {
                assertThat(waitUntil(() -> STARTED.get() == expected, CANCEL_LIMIT)).as("회차 " + round).isTrue();
                assertThat(socket.isConnected()).isTrue();
            }

            assertThat(waitUntil(() -> HELD.get() == expected, CANCEL_LIMIT)).as("회차 " + round + " 취소 도착").isTrue();
            assertThat(waitUntil(OPEN_STREAMS::isEmpty, CANCEL_LIMIT))
                    .as("회차 " + round + " 열린 스트림 " + OPEN_STREAMS.size()).isTrue();
        }
    }

    private static String bearer() {
        return "Bearer " + JwtUtils.generateToken(USER, "USER");
    }

    private Socket openStream(final String path) throws IOException {
        Socket socket = new Socket("localhost", port);
        socket.setSoTimeout((int) CANCEL_LIMIT.toMillis());
        String request = "GET " + path + " HTTP/1.1\r\n"
                + "Host: localhost:" + port + "\r\n"
                + "Accept: text/event-stream\r\n"
                + "Authorization: " + bearer() + "\r\n\r\n";
        socket.getOutputStream().write(request.getBytes(StandardCharsets.US_ASCII));
        socket.getOutputStream().flush();
        return socket;
    }

    private static void readUntil(final InputStream in, final String marker) throws IOException {
        StringBuilder seen = new StringBuilder();
        int next;
        while (seen.indexOf(marker) < 0 && (next = in.read()) >= 0) {
            seen.append((char) next);
        }
        assertThat(seen.toString()).contains(marker);
    }

    private static boolean waitUntil(final BooleanSupplier condition, final Duration limit) {
        long deadline = System.nanoTime() + limit.toNanos();
        while (!condition.getAsBoolean()) {
            if (System.nanoTime() >= deadline) {
                return false;
            }
            try {
                Thread.sleep(5);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return false;
            }
        }
        return true;
    }
}
