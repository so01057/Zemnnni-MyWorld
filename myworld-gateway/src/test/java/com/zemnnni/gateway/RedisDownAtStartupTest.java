package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse.BodyHandlers;
import java.time.Duration;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.stream.IntStream;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : RedisDownAtStartupTest
 * @작성일 : 2026-12-27
 * @설명 : 게이트웨이가 뜰 때부터 Redis가 답하지 않아도(첫 연결을 맺지 못함) 토큰이 실린 요청은 3초 안에 503이고, 토큰 없는 요청은
 *        그동안에도 바로 답하며, Redis가 돌아오면 저절로 풀리는지 검증 (T-111)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class RedisDownAtStartupTest {

    private static final String USER_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final FakeRedis REDIS = new FakeRedis();
    private static final DisposableServer BLOG = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> response.status(200).send()).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        REDIS.pause();
        REDIS.start();
        registry.add("REDIS_HOST", () -> "127.0.0.1");
        registry.add("REDIS_PORT", REDIS::port);
        registry.add("BLOG_SERVICE_URL", () -> "http://localhost:" + BLOG.port());
    }

    @AfterAll
    static void stopServers() {
        REDIS.resume();
        REDIS.stop();
        BLOG.disposeNow();
    }

    @LocalServerPort
    private int port;

    private final HttpClient client = HttpClient.newBuilder().version(HttpClient.Version.HTTP_1_1).build();

    @Test
    @DisplayName("첫 연결을 맺지 못하는 동안에도 503과 200이 제때 나가고, 돌아오면 풀린다")
    void firstConnectionDoesNotBlock() throws Exception {
        send(false).join();
        List<CompletableFuture<Answer>> withToken = IntStream.range(0, 200).mapToObj(i -> send(true)).toList();
        Thread.sleep(200);
        for (int i = 0; i < 20; i++) {
            Answer anonymous = send(false).join();
            assertThat(anonymous.status()).isEqualTo(200);
            assertThat(anonymous.took()).isLessThan(Duration.ofSeconds(1));
        }
        for (CompletableFuture<Answer> future : withToken) {
            assertThat(future.join().status()).isEqualTo(503);
            assertThat(future.join().took()).isLessThan(Duration.ofSeconds(3));
        }

        REDIS.resume();
        long started = System.nanoTime();
        while (send(true).join().status() != 200) {
            assertThat(Duration.ofNanos(System.nanoTime() - started)).isLessThan(Duration.ofSeconds(5));
            Thread.sleep(50);
        }
        System.out.printf("RedisDownAtStartupTest 회복 %d ms%n", Duration.ofNanos(System.nanoTime() - started).toMillis());
    }

    private CompletableFuture<Answer> send(final boolean withToken) {
        HttpRequest.Builder request = HttpRequest.newBuilder(URI.create("http://localhost:" + port + "/api/v1/blog/posts"))
                .timeout(Duration.ofSeconds(20));
        if (withToken) {
            request.header("Authorization", "Bearer " + JwtUtils.generateToken(USER_ID, "USER"));
        }
        long started = System.nanoTime();
        return client.sendAsync(request.build(), BodyHandlers.discarding())
                .thenApply(response -> new Answer(response.statusCode(), Duration.ofNanos(System.nanoTime() - started)));
    }

    private record Answer(int status, Duration took) {
    }
}
