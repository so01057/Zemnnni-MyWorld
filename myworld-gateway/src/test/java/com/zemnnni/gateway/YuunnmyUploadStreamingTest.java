package com.zemnnni.gateway;

import com.zemnnni.common.util.JwtUtils;
import io.netty.buffer.ByteBuf;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.core.io.ByteArrayResource;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.client.MultipartBodyBuilder;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.reactive.server.WebTestClient;
import org.springframework.web.reactive.function.BodyInserters;
import reactor.core.publisher.Mono;
import reactor.netty.DisposableServer;
import reactor.netty.http.server.HttpServer;

import java.time.Duration;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : YuunnmyUploadStreamingTest
 * @작성일 : 2026-12-17
 * @설명 : 게이트웨이를 실제로 띄워 yuunnmy 라우트로 큰 multipart 사진 업로드(25MB 한 장, 20MB 세 장)가 그대로 지나가고,
 *        허용 목록 밖 사용자는 본문이 서비스에 닿기 전에 403으로 막히는지 가짜 yuunnmy 서버로 검증 (T-40f)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class YuunnmyUploadStreamingTest {

    private static final String ALLOWED_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final String OTHER_ID = "01KQZ4V8T9W2X3Y4Z5A6B7C8DB";
    private static final int MB = 1024 * 1024;

    private static final AtomicLong RECEIVED_BYTES = new AtomicLong(-1);
    private static final AtomicReference<String> RECEIVED_PATH = new AtomicReference<>();
    private static final AtomicReference<String> RECEIVED_USER = new AtomicReference<>();

    /* 가짜 yuunnmy: 본문을 끝까지 읽어 바이트 수만 센다(모으지 않는다) */
    private static final DisposableServer YUUNNMY_STUB = HttpServer.create()
            .host("localhost")
            .port(0)
            .handle((request, response) -> {
                RECEIVED_PATH.set(request.uri());
                RECEIVED_USER.set(request.requestHeaders().get("X-User-Id"));
                return request.receive()
                        .map(ByteBuf::readableBytes)
                        .reduce(0L, (sum, size) -> sum + size)
                        .flatMap(total -> {
                            RECEIVED_BYTES.set(total);
                            String body = "{\"bytes\":" + total + "}";
                            return response.header("Content-Type", "application/json")
                                    .header("Content-Length", String.valueOf(body.length()))
                                    .sendString(Mono.just(body)).then();
                        });
            })
            .bindNow();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("YUUNNMY_SERVICE_URL", () -> "http://localhost:" + YUUNNMY_STUB.port());
        registry.add("YUUNNMY_ALLOWED_CHECK_ENABLED", () -> "true");
        registry.add("YUUNNMY_ALLOWED_USER_IDS", () -> ALLOWED_ID);
    }

    @AfterAll
    static void stopStub() {
        YUUNNMY_STUB.disposeNow();
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private WebTestClient client;

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
        RECEIVED_BYTES.set(-1);
        RECEIVED_PATH.set(null);
        RECEIVED_USER.set(null);
        client = WebTestClient.bindToServer().baseUrl("http://localhost:" + port)
                .responseTimeout(Duration.ofSeconds(60)).build();
    }

    private MultipartBodyBuilder photos(final int count, final int sizeMb) {
        MultipartBodyBuilder builder = new MultipartBodyBuilder();
        for (int i = 0; i < count; i++) {
            final String name = "photo-" + i + ".jpg";
            builder.part("file", new ByteArrayResource(new byte[sizeMb * MB]) {
                @Override
                public String getFilename() {
                    return name;
                }
            }, MediaType.IMAGE_JPEG);
        }
        return builder;
    }

    private WebTestClient.ResponseSpec upload(final String userId, final MultipartBodyBuilder body) {
        return client.post().uri("/api/v1/yuunnmy/review/reviews/01KQZ4V8T9W2X3Y4Z5A6B7C8DC/photos")
                .header("Authorization", "Bearer " + JwtUtils.generateToken(userId, "USER"))
                .contentType(MediaType.MULTIPART_FORM_DATA)
                .body(BodyInserters.fromMultipartData(body.build()))
                .exchange();
    }

    @Test
    @DisplayName("/yuunnmy/health 는 토큰 없이 yuunnmy의 /health로 간다")
    void healthGoesToYuunnmyWithoutToken() {
        client.get().uri("/yuunnmy/health").exchange().expectStatus().isOk();

        assertThat(RECEIVED_PATH.get()).isEqualTo("/health");
    }

    @Test
    @DisplayName("허용 사용자의 25MB 사진 한 장 업로드가 게이트웨이를 그대로 지나간다")
    void allowedUserUploadsOne25MbPhoto() {
        upload(ALLOWED_ID, photos(1, 25)).expectStatus().isOk()
                .expectBody().jsonPath("$.bytes").isEqualTo(RECEIVED_BYTES.get());

        assertThat(RECEIVED_BYTES.get()).isGreaterThan(25L * MB);
        assertThat(RECEIVED_USER.get()).isEqualTo(ALLOWED_ID);
        assertThat(RECEIVED_PATH.get()).isEqualTo("/api/v1/yuunnmy/review/reviews/01KQZ4V8T9W2X3Y4Z5A6B7C8DC/photos");
    }

    @Test
    @DisplayName("허용 사용자의 20MB 사진 세 장(요청 하나 60MB) 업로드가 게이트웨이를 그대로 지나간다")
    void allowedUserUploadsThree20MbPhotos() {
        upload(ALLOWED_ID, photos(3, 20)).expectStatus().isOk()
                .expectBody().jsonPath("$.bytes").isEqualTo(RECEIVED_BYTES.get());

        assertThat(RECEIVED_BYTES.get()).isGreaterThan(60L * MB);
    }

    @Test
    @DisplayName("허용 목록 밖 사용자의 업로드는 403이고 yuunnmy에 닿지 않는다")
    void otherUserUploadIsForbidden() {
        upload(OTHER_ID, photos(1, 1)).expectStatus().isEqualTo(HttpStatus.FORBIDDEN);

        assertThat(RECEIVED_PATH.get()).isNull();
    }
}
