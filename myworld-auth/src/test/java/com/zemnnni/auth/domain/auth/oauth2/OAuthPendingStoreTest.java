package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

import java.lang.management.ManagementFactory;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingStoreTest
 * @작성일 : 2026-12-24
 * @설명 : 소셜 로그인 대기 저장소 — 브라우저 묶기, 한 번만 쓰이기, 만료·상한 청소, 스레드를 늘리지 않기, 이메일 가리기 (T-66a)
 */
class OAuthPendingStoreTest {

    /* 시험이 시각을 직접 옮기는 시계 */
    private static final class MovingClock extends Clock {
        private Instant now = Instant.parse("2026-12-24T00:00:00Z");

        void advance(final Duration duration) {
            now = now.plus(duration);
        }

        @Override
        public ZoneId getZone() {
            return ZoneId.of("UTC");
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return now;
        }
    }

    private static PendingEntry entryWithEmail(final String email) {
        return new PendingEntry(OAuthPendingStore.STATUS_NEW, null, "KAKAO", "uid-1", email, true, "닉네임", Instant.MAX);
    }

    @Test
    @DisplayName("이메일은 @ 앞 첫 글자와 도메인만 보인다")
    void masksEmail() {
        assertThat(entryWithEmail("hong@example.com").maskedEmail()).isEqualTo("h***@example.com");
        assertThat(entryWithEmail("ab@example.com").maskedEmail()).isEqualTo("a***@example.com");
        assertThat(entryWithEmail(null).maskedEmail()).isEmpty();
        assertThat(entryWithEmail("  ").maskedEmail()).isEmpty();
    }

    @ParameterizedTest
    @ValueSource(strings = {"a@example.com", "@example.com", "no-at-sign", "a", "ab", "a@", "@", "a@b@example.com", "가@example.com"})
    @DisplayName("어떤 입력에도 가린 값은 원문과 같지 않고, @ 앞 부분을 통째로 담지 않는다")
    void maskNeverReturnsOriginal(final String email) {
        String masked = entryWithEmail(email).maskedEmail();

        assertThat(masked).isNotEqualTo(email).contains("***");
        int at = email.lastIndexOf('@');
        if (at < 0) {
            assertThat(masked).isEqualTo("***");
        } else if (at <= 1) {
            assertThat(masked).isEqualTo("***" + email.substring(at));
        }
    }

    @Test
    @DisplayName("브라우저에 묶기 전에는 읽지 못하고, 묶은 값이 맞을 때만 읽는다")
    void readableOnlyWithBoundBrowserKey() {
        OAuthPendingStore store = new OAuthPendingStore();
        String token = store.save(store.buildNew("KAKAO", "uid-1", "hong@example.com", true, "홍길동"));

        assertThat(store.get(token, null)).isNull();
        assertThat(store.get(token, "")).isNull();

        String key = store.bindBrowser(token);

        assertThat(key).hasSizeGreaterThanOrEqualTo(43);
        assertThat(store.get(token, key).provider()).isEqualTo("KAKAO");
        assertThat(store.get(token, null)).isNull();
        assertThat(store.get(token, "")).isNull();
        assertThat(store.get(token, key + "x")).isNull();
        assertThat(store.get(token, "wrong")).isNull();
        assertThat(store.consume(token, "wrong")).isNull();
        assertThat(store.get(token, key)).isNotNull();
    }

    @Test
    @DisplayName("한 번 묶은 대기 정보는 다시 묶이지 않고, 없는 토큰은 묶이지 않는다")
    void bindsOnce() {
        OAuthPendingStore store = new OAuthPendingStore();
        String token = store.save(store.buildNew("KAKAO", "uid-1", "", false, ""));

        String key = store.bindBrowser(token);

        assertThat(store.bindBrowser(token)).isNull();
        assertThat(store.bindBrowser("no-such-token")).isNull();
        assertThat(store.bindBrowser(null)).isNull();
        assertThat(store.get(token, key)).isNotNull();
    }

    @Test
    @DisplayName("다른 브라우저의 값으로는 남의 대기 정보를 읽지 못한다")
    void otherBrowserKeyDoesNotOpen() {
        OAuthPendingStore store = new OAuthPendingStore();
        String tokenA = store.save(store.buildNew("KAKAO", "uid-a", "", false, ""));
        String tokenB = store.save(store.buildNew("KAKAO", "uid-b", "", false, ""));
        String keyA = store.bindBrowser(tokenA);
        String keyB = store.bindBrowser(tokenB);

        assertThat(keyA).isNotEqualTo(keyB);
        assertThat(store.get(tokenA, keyB)).isNull();
        assertThat(store.consume(tokenB, keyA)).isNull();
    }

    @Test
    @DisplayName("쓰고 나면 지워진다")
    void consumedOnce() {
        OAuthPendingStore store = new OAuthPendingStore();
        String token = store.save(store.buildNew("GOOGLE", "uid-1", "", false, ""));
        String key = store.bindBrowser(token);

        assertThat(store.consume(token, key)).isNotNull();
        assertThat(store.consume(token, key)).isNull();
        assertThat(store.get(token, key)).isNull();
        assertThat(store.size()).isZero();
    }

    @Test
    @DisplayName("같은 토큰을 동시에 여러 번 써도 한 번만 값을 준다")
    void concurrentConsumeGivesOneWinner() throws Exception {
        OAuthPendingStore store = new OAuthPendingStore();
        int threads = 16;
        ExecutorService pool = Executors.newFixedThreadPool(threads);
        try {
            for (int round = 0; round < 200; round++) {
                String token = store.save(store.buildNew("GOOGLE", "uid-" + round, "", false, ""));
                String key = store.bindBrowser(token);
                CountDownLatch start = new CountDownLatch(1);
                List<Future<PendingEntry>> results = new ArrayList<>();
                for (int i = 0; i < threads; i++) {
                    Callable<PendingEntry> task = () -> {
                        start.await();
                        return store.consume(token, key);
                    };
                    results.add(pool.submit(task));
                }
                start.countDown();

                int winners = 0;
                for (Future<PendingEntry> result : results) {
                    if (result.get() != null) winners++;
                }
                assertThat(winners).isEqualTo(1);
            }
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("10분이 지나면 읽히지 않고 청소 때 지워진다")
    void expires() {
        MovingClock clock = new MovingClock();
        OAuthPendingStore store = new OAuthPendingStore(clock, 100);
        String token = store.save(store.buildNew("KAKAO", "uid-1", "", false, ""));
        String key = store.bindBrowser(token);
        String unused = store.save(store.buildNew("KAKAO", "uid-2", "", false, ""));

        clock.advance(OAuthPendingStore.TTL.minusSeconds(1));
        assertThat(store.get(token, key)).isNotNull();

        clock.advance(Duration.ofSeconds(2));
        assertThat(store.get(token, key)).isNull();
        assertThat(store.consume(token, key)).isNull();
        assertThat(store.bindBrowser(unused)).isNull();

        store.purgeExpired();
        assertThat(store.size()).isZero();
    }

    @Test
    @DisplayName("상한을 넘겨 쌓이지 않는다: 만료된 것을 먼저 치우고, 그래도 차면 가장 오래된 것을 지운다")
    void boundedSize() {
        MovingClock clock = new MovingClock();
        OAuthPendingStore store = new OAuthPendingStore(clock, 5);

        String oldest = store.save(store.buildNew("KAKAO", "uid-0", "", false, ""));
        String oldestKey = store.bindBrowser(oldest);
        for (int i = 1; i < 50; i++) {
            clock.advance(Duration.ofSeconds(1));
            store.save(store.buildNew("KAKAO", "uid-" + i, "", false, ""));
            assertThat(store.size()).isLessThanOrEqualTo(5);
        }
        assertThat(store.get(oldest, oldestKey)).isNull();

        String newest = store.save(store.buildNew("KAKAO", "uid-last", "", false, ""));
        assertThat(store.get(newest, store.bindBrowser(newest))).isNotNull();

        clock.advance(OAuthPendingStore.TTL.plusSeconds(1));
        String afterExpiry = store.save(store.buildNew("KAKAO", "uid-after", "", false, ""));
        assertThat(store.size()).isEqualTo(1);
        assertThat(store.get(afterExpiry, store.bindBrowser(afterExpiry))).isNotNull();
    }

    @Test
    @DisplayName("로그인을 여러 번 해도 스레드 수가 늘지 않는다")
    void savingDoesNotCreateThreads() {
        OAuthPendingStore store = new OAuthPendingStore();
        store.save(store.buildNew("KAKAO", "uid-warmup", "", false, ""));
        int before = ManagementFactory.getThreadMXBean().getThreadCount();
        long startedBefore = ManagementFactory.getThreadMXBean().getTotalStartedThreadCount();

        for (int i = 0; i < 500; i++) {
            String token = store.save(store.buildNew("KAKAO", "uid-" + i, "", false, ""));
            store.bindBrowser(token);
        }

        assertThat(ManagementFactory.getThreadMXBean().getTotalStartedThreadCount()).isEqualTo(startedBefore);
        assertThat(ManagementFactory.getThreadMXBean().getThreadCount()).isLessThanOrEqualTo(before);
    }
}
