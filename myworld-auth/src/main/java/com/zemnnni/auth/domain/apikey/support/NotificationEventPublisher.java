/**
 * @작성자 : zemnnni
 * @파일명 : NotificationEventPublisher
 * @작성일 : 2026-12-31
 * @설명 : 알림 이벤트를 Redis Stream에 보낸다(T-159g). 제한 시간까지만 기다리고, 넘기거나 실패하면 예외로 끝난다.
 *         기다리기를 그만둔 것도 뒤늦게 닿을 수 있으므로, 다시 보낼 때는 같은 dedupeKey를 쓴다
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.redis.BoundedRedisCalls;
import jakarta.annotation.PreDestroy;
import org.springframework.data.redis.connection.RedisStreamCommands.XAddOptions;
import org.springframework.data.redis.connection.stream.StreamRecords;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Component;

@Component
public class NotificationEventPublisher {

    /* 계약의 상한. 받는 쪽이 오래 멈춰도 스트림이 Redis를 다 쓰지 않는다 */
    private static final XAddOptions CAPPED = XAddOptions.maxlen(10_000).approximateTrimming(true);
    private static final long LIMIT_MS = 2000;

    private final StringRedisTemplate stringRedisTemplate;
    private final BoundedRedisCalls calls = new BoundedRedisCalls("auth-notification", "[NotificationEventPublisher] 알림 이벤트 보내기");

    public NotificationEventPublisher(final StringRedisTemplate stringRedisTemplate) {
        this.stringRedisTemplate = stringRedisTemplate;
    }

    public void publish(final NotificationEvent event) {
        calls.run(LIMIT_MS, () -> stringRedisTemplate.opsForStream()
                .add(StreamRecords.mapBacked(event.fields()).withStreamKey(NotificationEvent.STREAM), CAPPED));
    }

    @PreDestroy
    void stopCalls() {
        calls.stop();
    }
}
