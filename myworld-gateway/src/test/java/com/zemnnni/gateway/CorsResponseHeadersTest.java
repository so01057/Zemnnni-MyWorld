package com.zemnnni.gateway;

import org.junit.jupiter.api.AfterAll;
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

/**
 * @작성자 : zemnnni
 * @파일명 : CorsResponseHeadersTest
 * @작성일 : 2026-12-30
 * @설명 : 게이트웨이를 띄워, 뒤 서비스도 CORS 머리를 실어 보낼 때 화면이 받는 머리는 게이트웨이가 정한 것 하나뿐인지 검증
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class CorsResponseHeadersTest {

    private static final String SCREEN = "https://plan.zemnnni.com";

    private static final DisposableServer AUTH_STUB = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> response
                    .header(HttpHeaders.ACCESS_CONTROL_ALLOW_ORIGIN, "https://service.example.test")
                    .header(HttpHeaders.ACCESS_CONTROL_ALLOW_CREDENTIALS, "true")
                    .sendString(Mono.just("ok"))).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("AUTH_SERVICE_URL", () -> "http://localhost:" + AUTH_STUB.port());
    }

    @AfterAll
    static void stopStub() {
        AUTH_STUB.disposeNow();
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    @Test
    @DisplayName("겹친 CORS 머리는 하나만 남는다")
    void keepsOneCorsHeader() {
        WebTestClient.bindToServer().baseUrl("http://localhost:" + port).build()
                .get().uri("/api/v1/portal/services").header(HttpHeaders.ORIGIN, SCREEN).exchange()
                .expectStatus().isOk()
                .expectHeader().valueEquals(HttpHeaders.ACCESS_CONTROL_ALLOW_ORIGIN, SCREEN)
                .expectHeader().valueEquals(HttpHeaders.ACCESS_CONTROL_ALLOW_CREDENTIALS, "true");
    }
}
