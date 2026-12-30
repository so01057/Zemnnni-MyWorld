/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreateLimiter
 * @작성일 : 2026-12-30
 * @설명 : 한 사용자가 한 시간에 만드는 개인 API 키의 수를 센다(T-159e). auth가 여럿이어도 맞게 Redis에서 세고, 시각도 Redis의 것을 쓴다.
 *         Redis가 답하지 않으면 예외로 끝난다. 세지 못하면 만들지 않는다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.redis.BoundedRedisCalls;
import com.zemnnni.common.util.UlidUtils;
import jakarta.annotation.PreDestroy;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.data.redis.core.script.RedisScript;
import org.springframework.stereotype.Component;

import java.time.Duration;
import java.util.List;

@Component
public class ApiKeyCreateLimiter {

    static final int MAX_CREATES = 10;
    static final Duration WINDOW = Duration.ofHours(1);
    /* 뒤에 사용자 id가 붙는다 */
    static final String KEY_PREFIX = "auth:apikey:creates:";
    private static final long LIMIT_MS = 2000;

    /* 창 안에 만든 시각을 모은다. 자리가 있으면 적고 0을, 없으면 가장 오래된 것이 창을 벗어날 때까지 남은 밀리초를 돌려준다 */
    static final RedisScript<Long> TAKE = new DefaultRedisScript<>("""
            local time = redis.call('TIME')
            local now = time[1] * 1000 + math.floor(time[2] / 1000)
            local window = tonumber(ARGV[2])
            redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - window)
            if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[1]) then
              local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
              return oldest[2] + window - now
            end
            redis.call('ZADD', KEYS[1], now, ARGV[3])
            redis.call('PEXPIRE', KEYS[1], window)
            return 0
            """, Long.class);

    private final StringRedisTemplate stringRedisTemplate;
    private final BoundedRedisCalls calls = new BoundedRedisCalls("auth-api-key-limit", "[ApiKeyCreateLimiter] API 키 만들기 횟수 세기");

    public ApiKeyCreateLimiter(final StringRedisTemplate stringRedisTemplate) {
        this.stringRedisTemplate = stringRedisTemplate;
    }

    /* 만들기 한 번을 센다. 이미 다 썼으면 ApiKeyCreateLimitException(429)을 던진다 */
    public void take(final String userId) {
        final Long waitMs = calls.call(LIMIT_MS, () -> stringRedisTemplate.execute(TAKE, List.of(KEY_PREFIX + userId),
                String.valueOf(MAX_CREATES), String.valueOf(WINDOW.toMillis()), UlidUtils.generate()));
        if (waitMs == null) {
            throw new IllegalStateException("[ApiKeyCreateLimiter] 센 결과가 없음");
        }
        if (waitMs > 0) {
            throw new ApiKeyCreateLimitException(Duration.ofMillis(waitMs + 999).toSeconds());
        }
    }

    @PreDestroy
    void stopCalls() {
        calls.stop();
    }
}
