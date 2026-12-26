package com.zemnnni.gateway;

import com.zemnnni.gateway.filter.AuthRateLimitProperties;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.reactive.server.WebTestClient;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : PublicAuthRateLimitTest
 * @작성일 : 2026-12-26
 * @설명 : 게이트웨이를 기본 프로필과 쿠버네티스 조건(전달 머리 처리가 켜짐)으로 띄워, 운영 기본 한도가 쓰이고 클라이언트가 보낸 전달 머리로는
 *        제한을 벗어나지 못하는지 검증. 시험마다 다른 묶음이나 주소를 써서 서로 섞이지 않는다
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = "spring.main.cloud-platform=kubernetes")
class PublicAuthRateLimitTest {

    private static final DisposableServer AUTH_STUB = HttpServer.create().host("localhost").port(0)
            .handle((request, response) -> response.status(200).send()).bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("AUTH_SERVICE_URL", () -> "http://localhost:" + AUTH_STUB.port());
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @Autowired
    private AuthRateLimitProperties limits;

    @LocalServerPort
    private int port;

    private WebTestClient client;

    @BeforeEach
    void setUp() {
        client = WebTestClient.bindToServer().baseUrl("http://localhost:" + port).build();
    }

    @Test
    @DisplayName("기본 프로필은 코드에 적은 운영 한도를 쓴다")
    void defaultProfileUsesProductionLimits() {
        assertThat(limits).isEqualTo(new AuthRateLimitProperties(10, 120, 30, 120, 20000));
    }

    @Test
    @DisplayName("X-Real-Ip가 같으면 X-Forwarded-For와 Forwarded를 바꿔도 같은 클라이언트로 센다")
    void forwardedHeadersDoNotChangeClient() {
        for (int i = 0; i < 10; i++) {
            login("192.0.2.20", i).expectStatus().isOk();
        }

        login("192.0.2.20", 99).expectStatus().isEqualTo(429)
                .expectHeader().valueEquals("Retry-After", "6")
                .expectBody().jsonPath("$.code").isEqualTo("GATEWAY429")
                .jsonPath("$.detail").isEqualTo("요청이 너무 많아요. 잠시 뒤에 다시 시도해 주세요.");
        login("192.0.2.21", 99).expectStatus().isOk();
    }

    @Test
    @DisplayName("X-Real-Ip가 없거나 주소 하나가 아니면 연결한 상대의 주소로 센다")
    void fallsBackToConnectionAddress() {
        String[] unusable = {null, "", "not-an-address", "192.0.2.30, 192.0.2.31"};
        for (int i = 0; i < 10; i++) {
            login(unusable[i % unusable.length], i).expectStatus().isOk();
        }

        for (String realIp : unusable) {
            login(realIp, 99).expectStatus().isEqualTo(429);
        }
    }

    private WebTestClient.ResponseSpec login(final String realIp, final int forged) {
        return client.post().uri("/api/v1/auth/login")
                .headers(headers -> {
                    headers.set("X-Forwarded-For", "198.51.100." + forged);
                    headers.set("Forwarded", "for=198.51.100." + forged);
                    if (realIp != null) {
                        headers.set("X-Real-Ip", realIp);
                    }
                })
                .exchange();
    }
}
