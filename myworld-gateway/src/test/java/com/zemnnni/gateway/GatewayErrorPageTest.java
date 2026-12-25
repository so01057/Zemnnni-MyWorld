package com.zemnnni.gateway;

import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.http.MediaType;
import org.springframework.test.web.reactive.server.WebTestClient;

import java.nio.charset.StandardCharsets;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayErrorPageTest
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이를 실제로 띄워, 라우트가 없는 경로의 404가 기본 오류 화면이 아니라 브라우저 요청에는 짧은 안내 화면,
 *        API 요청에는 ProblemDetail JSON으로 나가고 no-store·nosniff 헤더가 실리는지 검증
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class GatewayErrorPageTest {

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private WebTestClient client;

    @BeforeEach
    void setUp() {
        client = WebTestClient.bindToServer().baseUrl("http://localhost:" + port).build();
    }

    @Test
    @DisplayName("라우트가 없는 경로를 브라우저로 열면 404와 짧은 안내 화면이 나온다")
    void unknownRoute_forBrowser_returnsShortNotice() {
        client.get().uri("/no-such-route/page")
                .accept(MediaType.TEXT_HTML)
                .exchange()
                .expectStatus().isNotFound()
                .expectHeader().contentType(new MediaType(MediaType.TEXT_HTML, StandardCharsets.UTF_8))
                .expectHeader().valueEquals("Cache-Control", "no-store")
                .expectHeader().valueEquals("X-Content-Type-Options", "nosniff")
                .expectBody(String.class)
                .value(body -> assertThat(body).contains("요청을 처리할 수 없어요")
                        .doesNotContain("Whitelabel").doesNotContain("no-such-route"));
    }

    @Test
    @DisplayName("라우트가 없는 경로를 API로 부르면 404 ProblemDetail JSON(COMMON404)이 나온다")
    void unknownRoute_forApi_returnsProblemJson() {
        client.get().uri("/no-such-route/page")
                .accept(MediaType.APPLICATION_JSON)
                .exchange()
                .expectStatus().isNotFound()
                .expectHeader().contentType(MediaType.APPLICATION_PROBLEM_JSON)
                .expectHeader().valueEquals("Cache-Control", "no-store")
                .expectHeader().valueEquals("X-Content-Type-Options", "nosniff")
                .expectBody()
                .jsonPath("$.code").isEqualTo("COMMON404")
                .jsonPath("$.status").isEqualTo(404);
    }
}
