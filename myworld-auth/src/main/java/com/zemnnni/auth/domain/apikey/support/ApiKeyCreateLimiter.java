/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreateLimiter
 * @작성일 : 2026-12-30
 * @설명 : 한 사용자가 한 시간에 만드는 개인 API 키의 수를 센다(T-159e). 세지 못하면 예외로 끝나고 만들지 않는다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import jakarta.annotation.PreDestroy;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;

@Component
public class ApiKeyCreateLimiter {

    static final int MAX_CREATES = 10;
    static final Duration WINDOW = Duration.ofHours(1);
    /* 뒤에 사용자 id가 붙는다 */
    static final String KEY_PREFIX = "auth:apikey:creates:";

    private final RedisWindowCounter counter;

    public ApiKeyCreateLimiter(final StringRedisTemplate stringRedisTemplate) {
        this.counter = new RedisWindowCounter(stringRedisTemplate, KEY_PREFIX, MAX_CREATES, WINDOW,
                "auth-api-key-limit", "[ApiKeyCreateLimiter] API 키 만들기 횟수 세기");
    }

    /* 만들기 한 번을 센다. 이미 다 썼으면 429를 던진다 */
    public void take(final String userId) {
        final long waitSeconds = counter.take(userId);
        if (waitSeconds > 0) {
            throw new ApiKeyLimitException(AuthErrorCode.API_KEY_CREATE_TOO_MANY, waitSeconds);
        }
    }

    @PreDestroy
    void stopCalls() {
        counter.stop();
    }
}
