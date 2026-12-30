/**
 * @작성자 : zemnnni
 * @파일명 : RedisWindowCounter
 * @작성일 : 2026-12-31
 * @설명 : 한 사용자가 정해진 시간 안에 한 일의 횟수를 Redis에서 센다(T-159e, T-159g). auth가 여럿이어도 맞고, 시각도 Redis의 것을 쓴다.
 *         Redis가 답하지 않으면 예외로 끝난다. 세지 못하면 그 일을 하지 않는다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.redis.BoundedRedisCalls;
import com.zemnnni.common.util.UlidUtils;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.script.DefaultRedisScript;
import org.springframework.data.redis.core.script.RedisScript;

import java.time.Duration;
import java.util.List;

final class RedisWindowCounter {

    private static final long LIMIT_MS = 2000;

    /* 창 안에 한 시각을 모은다. 자리가 있으면 적고 0을, 없으면 가장 오래된 것이 창을 벗어날 때까지 남은 밀리초를 돌려준다 */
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
    private final String keyPrefix;
    private final int max;
    private final Duration window;
    private final String taskName;
    private final BoundedRedisCalls calls;

    /* 키 이름은 keyPrefix 뒤에 사용자 id를 붙인다 */
    RedisWindowCounter(final StringRedisTemplate stringRedisTemplate, final String keyPrefix, final int max, final Duration window,
                       final String threadName, final String taskName) {
        this.stringRedisTemplate = stringRedisTemplate;
        this.keyPrefix = keyPrefix;
        this.max = max;
        this.window = window;
        this.taskName = taskName;
        this.calls = new BoundedRedisCalls(threadName, taskName);
    }

    /* 한 번을 세고 0을 돌려준다. 이미 다 썼으면 세지 않고 기다릴 초를 돌려준다 */
    long take(final String userId) {
        final Long waitMs = calls.call(LIMIT_MS, () -> stringRedisTemplate.execute(TAKE, List.of(keyPrefix + userId),
                String.valueOf(max), String.valueOf(window.toMillis()), UlidUtils.generate()));
        if (waitMs == null) {
            throw new IllegalStateException(taskName + " 결과가 없음");
        }
        return waitMs > 0 ? Duration.ofMillis(waitMs + 999).toSeconds() : 0;
    }

    void clear(final String userId) {
        calls.run(LIMIT_MS, () -> stringRedisTemplate.delete(keyPrefix + userId));
    }

    void stop() {
        calls.stop();
    }
}
