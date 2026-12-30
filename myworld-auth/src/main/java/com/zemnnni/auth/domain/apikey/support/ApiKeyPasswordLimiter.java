/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyPasswordLimiter
 * @작성일 : 2026-12-31
 * @설명 : 개인 API 키를 만들 때 비밀번호를 틀린 횟수를 센다(T-159g). 로그인 실패 횟수(LoginAttemptLimiter)와 따로 센다.
 *         견주기 전에 자리를 하나 쓰고(take) 맞으면 지운다(clear). 그래서 한꺼번에 보내도 정해진 횟수보다 많이 견주지 못한다.
 *         세지 못하면 예외로 끝나고 견주지 않는다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import jakarta.annotation.PreDestroy;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

import java.time.Duration;

@Component
public class ApiKeyPasswordLimiter {

    static final int MAX_FAILURES = 5;
    static final Duration WINDOW = Duration.ofMinutes(15);
    /* 뒤에 사용자 id가 붙는다 */
    static final String KEY_PREFIX = "auth:apikey:password-failures:";

    private final RedisWindowCounter counter;

    public ApiKeyPasswordLimiter(final StringRedisTemplate stringRedisTemplate) {
        this.counter = new RedisWindowCounter(stringRedisTemplate, KEY_PREFIX, MAX_FAILURES, WINDOW,
                "auth-api-key-password", "[ApiKeyPasswordLimiter] 비밀번호 확인 횟수 세기");
    }

    /* 견주기 한 번을 틀린 것으로 센다. 이미 다 썼으면 429를 던진다 */
    public void take(final String userId) {
        final long waitSeconds = counter.take(userId);
        if (waitSeconds > 0) {
            throw new ApiKeyLimitException(AuthErrorCode.API_KEY_PASSWORD_TOO_MANY, waitSeconds);
        }
    }

    /* 맞혔을 때 0으로 돌린다 */
    public void clear(final String userId) {
        counter.clear(userId);
    }

    @PreDestroy
    void stopCalls() {
        counter.stop();
    }
}
