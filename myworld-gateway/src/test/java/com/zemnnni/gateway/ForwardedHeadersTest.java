package com.zemnnni.gateway;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.http.HttpHeaders;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.reactive.server.WebTestClient;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.util.List;
import java.util.function.Consumer;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ForwardedHeadersTest
 * @작성일 : 2026-12-29
 * @설명 : 게이트웨이를 쿠버네티스 조건으로 띄워, 앞단이 적은 사용자 주소와 https가 뒤 서비스까지 그대로 가는지 검증.
 *        뒤 서비스는 이 값으로 사용자 주소와 https를 판단한다. 값은 모두 지어낸 것이다
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = "spring.main.cloud-platform=kubernetes")
class ForwardedHeadersTest {

    private static final List<String> NAMES = List.of("X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-Port");

    /* 받은 전달 머리를 한 줄에 하나씩 본문으로 돌려준다 */
    private static final DisposableServer AUTH_STUB = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> {
                StringBuilder seen = new StringBuilder();
                NAMES.forEach(name -> seen.append(name).append('=').append(request.requestHeaders().getAll(name)).append('\n'));
                return response.sendString(Mono.just(seen.toString()));
            }).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("AUTH_SERVICE_URL", () -> "http://localhost:" + AUTH_STUB.port());
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private WebTestClient client;

    @BeforeEach
    void setUp() {
        client = WebTestClient.bindToServer().baseUrl("http://localhost:" + port).build();
    }

    private String seenByService(final Consumer<HttpHeaders> headers) {
        return client.get().uri("/api/v1/portal/services").headers(headers).exchange()
                .expectStatus().isOk().expectBody(String.class).returnResult().getResponseBody();
    }

    @Test
    @DisplayName("앞단이 적은 사용자 주소와 https, 주소 이름이 뒤 서비스까지 간다")
    void passesProxyHeaders() {
        String seen = seenByService(headers -> {
            headers.set("X-Forwarded-For", "203.0.113.7");
            headers.set("X-Forwarded-Proto", "https");
            headers.set("X-Forwarded-Host", "api.example.test");
            headers.set("X-Forwarded-Port", "443");
        });

        assertThat(seen.lines()).containsExactly(
                "X-Forwarded-For=[203.0.113.7,203.0.113.7]",
                "X-Forwarded-Proto=[https,https]",
                "X-Forwarded-Host=[api.example.test,api.example.test]",
                "X-Forwarded-Port=[443,443]");
    }

    @Test
    @DisplayName("for가 없는 Forwarded가 와도 요청은 뒤 서비스까지 간다")
    void acceptsForwardedWithoutFor() {
        assertThat(seenByService(headers -> headers.set("Forwarded", "proto=https"))).contains("X-Forwarded-Proto=");
    }
}
