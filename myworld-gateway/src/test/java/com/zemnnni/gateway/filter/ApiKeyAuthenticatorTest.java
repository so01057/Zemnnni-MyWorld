package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.CommonErrorCode;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import reactor.core.publisher.Mono;

import java.time.Duration;
import java.util.concurrent.atomic.AtomicLong;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.timeout;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyAuthenticatorTest
 * @작성일 : 2026-12-31
 * @설명 : 멈춘 시계로 개인 API 키의 분당 한도와 쓴 시각을 적는 간격을 검증 (T-159b). 경로와 헤더는 ApiKeyRouteTest가 본다
 */
class ApiKeyAuthenticatorTest {

    private static final String KEY = "mwk_" + "a".repeat(43);
    private static final String PATH = "/api/v1/notify/send";
    private static final ApiKeyAuthenticator.Accepted ACCEPTED = new ApiKeyAuthenticator.Accepted("user-1", "key-1");

    private final AtomicLong clock = new AtomicLong();
    @SuppressWarnings("unchecked")
    private final ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
    private ApiKeyAuthenticator authenticator;

    @BeforeEach
    void setUp() {
        ReactiveStringRedisTemplate redis = mock(ReactiveStringRedisTemplate.class);
        given(redis.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.just("{\"userId\":\"user-1\",\"keyId\":\"key-1\",\"scopes\":[\"notify:send\"],\"later\":1}"));
        given(values.set(anyString(), anyString(), any(Duration.class))).willReturn(Mono.just(true));
        authenticator = new ApiKeyAuthenticator(new RedisValueLookup(redis), redis, new ApiKeyRateLimitProperties(60, 20, 1000), clock::get);
    }

    @Test
    @DisplayName("키마다 60번까지 통하고 61번째는 429다. 1초 뒤 하나가 다시 찬다")
    void keyLimit() {
        for (int i = 0; i < 60; i++) {
            assertThat(call(KEY, "192.0.2.1", PATH)).isEqualTo(ACCEPTED);
        }
        assertThat(call(KEY, "192.0.2.2", PATH)).isEqualTo(new ApiKeyAuthenticator.Rejected(GatewayErrorCode.TOO_MANY_REQUESTS, 1));

        clock.addAndGet(Duration.ofSeconds(1).toNanos());
        assertThat(call(KEY, "192.0.2.1", PATH)).isEqualTo(ACCEPTED);
    }

    @Test
    @DisplayName("403으로 끝난 요청도 키의 한도에 든다")
    void forbiddenRequestsCount() {
        for (int i = 0; i < 60; i++) {
            assertThat(call(KEY, "192.0.2.1", "/api/v1/notify/rooms")).isEqualTo(new ApiKeyAuthenticator.Rejected(CommonErrorCode.FORBIDDEN, 0));
        }
        assertThat(call(KEY, "192.0.2.1", PATH)).isEqualTo(new ApiKeyAuthenticator.Rejected(GatewayErrorCode.TOO_MANY_REQUESTS, 1));
        verify(values, never()).set(anyString(), anyString(), any(Duration.class));
    }

    @Test
    @DisplayName("틀린 키는 주소마다 20번까지 401이고 21번째는 429다. 다른 주소와 맞는 키는 그대로다")
    void rejectedKeyLimit() {
        given(values.get(anyString())).willReturn(Mono.empty());
        for (int i = 0; i < 20; i++) {
            assertThat(call(i % 2 == 0 ? KEY : "wrong", "192.0.2.1", PATH)).isEqualTo(new ApiKeyAuthenticator.Rejected(CommonErrorCode.UNAUTHORIZED, 0));
        }
        assertThat(call(KEY, "192.0.2.1", PATH)).isEqualTo(new ApiKeyAuthenticator.Rejected(GatewayErrorCode.TOO_MANY_REQUESTS, 3));
        assertThat(call(KEY, "192.0.2.2", PATH)).isEqualTo(new ApiKeyAuthenticator.Rejected(CommonErrorCode.UNAUTHORIZED, 0));

        given(values.get(anyString())).willReturn(Mono.just("{\"userId\":\"user-1\",\"keyId\":\"key-1\",\"scopes\":[\"notify:send\"]}"));
        assertThat(call(KEY, "192.0.2.1", PATH)).isEqualTo(ACCEPTED);
    }

    @Test
    @DisplayName("쓴 시각은 1분이 지나면 다시 적는다")
    void usedTimeIsWrittenAgainAfterMinute() {
        call(KEY, "192.0.2.1", PATH);
        call(KEY, "192.0.2.1", PATH);
        verify(values, timeout(2000).times(1)).set(eq(AuthConstants.apiKeyUsedKey("key-1")), anyString(), eq(Duration.ofDays(1)));

        clock.addAndGet(Duration.ofMinutes(1).toNanos());
        call(KEY, "192.0.2.1", PATH);
        verify(values, timeout(2000).times(2)).set(eq(AuthConstants.apiKeyUsedKey("key-1")), anyString(), eq(Duration.ofDays(1)));
    }

    @Test
    @DisplayName("한도가 1보다 작으면 만들어지지 않는다")
    void limitsMustBePositive() {
        assertThatThrownBy(() -> new ApiKeyRateLimitProperties(0, 20, 10)).isInstanceOf(IllegalArgumentException.class);
        assertThatThrownBy(() -> new ApiKeyRateLimitProperties(60, 0, 10)).isInstanceOf(IllegalArgumentException.class);
        assertThatThrownBy(() -> new ApiKeyRateLimitProperties(60, 20, 0)).isInstanceOf(IllegalArgumentException.class);
    }

    private ApiKeyAuthenticator.Decision call(final String key, final String client, final String path) {
        return authenticator.authenticate(MockServerHttpRequest.post(path).header(AuthConstants.API_KEY_HEADER, key)
                .header(ClientAddress.HEADER_REAL_IP, client).build(), "POST", path, path).block(Duration.ofSeconds(5));
    }
}
