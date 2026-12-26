package com.zemnnni.gateway.filter;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.Duration;
import java.util.concurrent.atomic.AtomicLong;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : TokenBucketsTest
 * @작성일 : 2026-12-26
 * @설명 : 토큰 버킷의 한도, 다시 차는 속도, 항목 상한과 오래된 항목 치우기를 검증
 */
class TokenBucketsTest {

    private final AtomicLong now = new AtomicLong(-5_000_000_000L);

    @Test
    @DisplayName("한도만큼 쓰고 나면 거절하고, 남은 초를 알려 주고, 그 시간이 지나면 하나를 다시 쓴다")
    void refillsEvenly() {
        TokenBuckets buckets = new TokenBuckets(10, now::get);
        for (int i = 0; i < 10; i++) {
            assertThat(buckets.take("a", 10)).isZero();
        }

        assertThat(buckets.take("a", 10)).isEqualTo(6);
        advance(Duration.ofSeconds(4));
        assertThat(buckets.take("a", 10)).isEqualTo(2);
        advance(Duration.ofSeconds(2));
        assertThat(buckets.take("a", 10)).isZero();
        assertThat(buckets.take("a", 10)).isEqualTo(6);
        assertThat(buckets.take("b", 10)).isZero();
    }

    @Test
    @DisplayName("항목 수는 상한을 넘지 않고, 가장 오래 쓰지 않은 것부터 지운다")
    void evictsLeastRecentlyUsed() {
        TokenBuckets buckets = new TokenBuckets(3, now::get);
        for (String key : new String[]{"a", "b", "c", "a", "d"}) {
            buckets.take(key, 1);
        }

        assertThat(buckets.size()).isEqualTo(3);
        assertThat(buckets.take("a", 1)).as("최근에 쓴 a는 남아 있다").isPositive();
        assertThat(buckets.take("b", 1)).as("가장 오래된 b는 지워졌다").isZero();
        for (int i = 0; i < 1000; i++) {
            buckets.take("many" + i, 1);
        }
        assertThat(buckets.size()).isEqualTo(3);
    }

    @Test
    @DisplayName("다시 가득 찬 항목은 다음 요청 때 치운다")
    void removesFullEntries() {
        TokenBuckets buckets = new TokenBuckets(10, now::get);
        buckets.take("a", 10);
        buckets.take("b", 10);
        advance(Duration.ofSeconds(59));
        buckets.take("b", 10);
        advance(Duration.ofSeconds(1));
        buckets.take("c", 10);

        assertThat(buckets.size()).isEqualTo(2);
    }

    private void advance(final Duration duration) {
        now.addAndGet(duration.toNanos());
    }
}
