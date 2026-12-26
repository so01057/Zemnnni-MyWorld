package com.zemnnni.gateway.filter;

import java.time.Duration;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.function.LongSupplier;

/**
 * @작성자 : zemnnni
 * @파일명 : TokenBuckets
 * @작성일 : 2026-12-26
 * @설명 : 이름마다 토큰 버킷 하나를 메모리에 둔다. 버킷은 분당 한도만큼 차 있다가 고르게 다시 찬다. 버킷은 "다시 가득 차는 시각" 하나로
 *        적는다. 이미 가득 찬 버킷은 없는 것과 같아 지우고, 상한을 넘으면 가장 오래 쓰지 않은 것부터 지운다.
 */
final class TokenBuckets {

    private static final long MINUTE_NANOS = Duration.ofMinutes(1).toNanos();
    private static final long SECOND_NANOS = Duration.ofSeconds(1).toNanos();

    private final int maxEntries;
    private final LongSupplier nanoTime;
    /* 이름 → 다시 가득 차는 시각(nanoTime). 마지막에 쓴 순서라 맨 앞이 가장 오래 쓰지 않은 것이다 */
    private final LinkedHashMap<String, Long> fullAt = new LinkedHashMap<>(16, 0.75f, true);

    TokenBuckets(final int maxEntries, final LongSupplier nanoTime) {
        this.maxEntries = maxEntries;
        this.nanoTime = nanoTime;
    }

    /* 토큰 하나를 쓴다. 썼으면 0, 없으면 하나가 찰 때까지 남은 초(1 이상) */
    synchronized long take(final String key, final int perMinute) {
        long now = nanoTime.getAsLong();
        removeFull(now);
        long tokenNanos = MINUTE_NANOS / perMinute;
        Long previous = fullAt.get(key);
        long untilFull = previous == null ? 0 : Math.max(0, previous - now);
        long wait = untilFull + tokenNanos - MINUTE_NANOS;
        if (wait > 0) {
            return Math.ceilDiv(wait, SECOND_NANOS);
        }
        fullAt.put(key, now + untilFull + tokenNanos);
        if (fullAt.size() > maxEntries) {
            fullAt.pollFirstEntry();
        }
        return 0;
    }

    synchronized int size() {
        return fullAt.size();
    }

    private void removeFull(final long now) {
        Iterator<Long> oldest = fullAt.values().iterator();
        while (oldest.hasNext() && oldest.next() - now <= 0) {
            oldest.remove();
        }
    }
}
