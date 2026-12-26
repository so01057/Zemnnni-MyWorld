package com.zemnnni.auth.domain.auth.support;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.http.HttpHeaders;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZoneOffset;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.catchThrowableOfType;

/**
 * @작성자 : zemnnni
 * @파일명 : LoginAttemptLimiterTest
 * @작성일 : 2026-12-27
 * @설명 : 한 아이디의 로그인 실패를 세는 규칙(T-113): 창, 초기화, 자리 잡기, 항목 상한, 로그. 값은 모두 지어낸 것이다
 */
@ExtendWith(OutputCaptureExtension.class)
class LoginAttemptLimiterTest {

    private static final String LOG_LINE = "잇달아 틀려";

    private static final class MovableClock extends Clock {
        private Instant now = Instant.parse("2026-12-27T00:00:00Z");

        void advance(final Duration duration) {
            now = now.plus(duration);
        }

        @Override
        public Instant instant() {
            return now;
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }
    }

    private final MovableClock clock = new MovableClock();
    private final LoginAttemptLimiter limiter = new LoginAttemptLimiter(clock, 3);

    private void fail(final String loginId, final String userId, final int times) {
        for (int i = 0; i < times; i++) {
            try (LoginAttemptLimiter.Attempt attempt = limiter.begin(loginId)) {
                attempt.failed(userId);
            }
        }
    }

    private void succeed(final String loginId, final String userId) {
        try (LoginAttemptLimiter.Attempt attempt = limiter.begin(loginId)) {
            attempt.succeeded(userId);
        }
    }

    private long rejectedRetryAfter(final String loginId) {
        TooManyLoginAttemptsException rejected =
                catchThrowableOfType(() -> limiter.begin(loginId), TooManyLoginAttemptsException.class);
        assertThat(rejected).isNotNull();
        return Long.parseLong(rejected.getHeaders().getFirst(HttpHeaders.RETRY_AFTER));
    }

    @Test
    @DisplayName("가장 오래된 실패가 15분을 지나면 한 자리가 다시 난다")
    void opensWhenOldestFailureExpires() {
        fail("user", "id-1", 1);
        clock.advance(Duration.ofMinutes(5));
        fail("user", "id-1", 19);

        assertThat(rejectedRetryAfter("user")).isEqualTo(600);
        clock.advance(Duration.ofMinutes(10).minusMillis(1));
        assertThat(rejectedRetryAfter("user")).isEqualTo(1);
        clock.advance(Duration.ofMillis(1));
        fail("user", "id-1", 1);
        assertThat(rejectedRetryAfter("user")).isEqualTo(300);
    }

    @Test
    @DisplayName("맞게 로그인하면 0으로 돌아가고 항목도 남지 않는다")
    void successResets() {
        fail("user", "id-1", 19);
        succeed("user", "id-1");
        assertThat(limiter.size()).isZero();
        fail("user", "id-1", 20);
        rejectedRetryAfter("user");
    }

    @Test
    @DisplayName("대소문자와 앞뒤 공백을 바꿔도 같은 수로 센다")
    void variantsShareTheCount() {
        fail("User", "id-1", 7);
        fail(" user", null, 7);
        fail("USER\u3000", null, 6);

        for (String variant : new String[] {"user", "uSER", "  user "}) {
            rejectedRetryAfter(variant);
        }
    }

    @Test
    @DisplayName("대소문자만 다른 다른 계정으로 로그인해도 이 계정의 실패는 남는다")
    void otherAccountSuccessKeepsFailures() {
        fail("User", "id-1", 19);
        succeed("user", "id-2");
        fail("User", "id-1", 1);
        rejectedRetryAfter("User");
    }

    @Test
    @DisplayName("견주는 중인 요청도 자리를 차지하고, 결과 없이 닫으면 돌려준다")
    void attemptsInProgressTakePlaces() {
        fail("user", "id-1", 19);
        LoginAttemptLimiter.Attempt attempt = limiter.begin("user");
        assertThat(rejectedRetryAfter("user")).isEqualTo(LoginAttemptLimiter.BUSY_RETRY_AFTER_SECONDS);
        attempt.close();
        attempt.close();
        fail("user", "id-1", 1);
        rejectedRetryAfter("user");
    }

    @Test
    @DisplayName("항목 상한에 닿아도 세고 있는 아이디를 밀어내지 않고 새 아이디를 받지 않으며, 지난 항목이 치워지면 다시 받는다")
    void fullTableKeepsCounting() {
        fail("target", "id-1", 20);
        fail("a", null, 1);
        fail("b", null, 1);

        for (int i = 0; i < 50; i++) {
            assertThat(rejectedRetryAfter("new-" + i)).isEqualTo(LoginAttemptLimiter.FULL_RETRY_AFTER_SECONDS);
        }
        rejectedRetryAfter("target");
        fail("a", null, 1);
        assertThat(limiter.size()).isEqualTo(3);

        clock.advance(LoginAttemptLimiter.WINDOW);
        fail("new-0", null, 1);
        assertThat(limiter.size()).isLessThanOrEqualTo(3);
    }

    @Test
    @DisplayName("주기 청소는 지난 항목만 치운다")
    void purgeRemovesOnlyExpired() {
        fail("old", null, 1);
        clock.advance(Duration.ofMinutes(10));
        fail("recent", null, 1);
        clock.advance(Duration.ofMinutes(5));
        limiter.purgeExpired();
        assertThat(limiter.size()).isEqualTo(1);
    }

    @Test
    @DisplayName("로그는 아이디마다 15분에 한 줄이고, 넣은 아이디 없이 찾은 계정의 userId만 적는다")
    void logsOncePerWindow(final CapturedOutput output) {
        fail("typed-known", "id-1", 1);
        clock.advance(Duration.ofMinutes(14));
        fail("typed-known", "id-1", 19);
        fail("typed-unknown", null, 20);
        for (int i = 0; i < 5; i++) {
            rejectedRetryAfter("typed-known");
            rejectedRetryAfter("typed-unknown");
        }
        assertThat(output.getAll().split(LOG_LINE, -1)).hasSize(3);
        assertThat(output.getAll()).contains("userId: id-1").contains("userId: 없음").doesNotContain("typed-");

        clock.advance(LoginAttemptLimiter.WINDOW);
        limiter.purgeExpired();
        fail("typed-known", "id-1", 20);
        rejectedRetryAfter("typed-known");
        assertThat(output.getAll().split(LOG_LINE, -1)).hasSize(4);
    }

    @Test
    @DisplayName("제한이 풀렸다가 15분 안에 다시 걸려도 로그를 더 남기지 않는다")
    void doesNotLogAgainWithinWindow(final CapturedOutput output) {
        fail("typed", "id-1", 20);
        clock.advance(Duration.ofMinutes(14));
        rejectedRetryAfter("typed");
        clock.advance(Duration.ofMinutes(1));
        limiter.purgeExpired();
        fail("typed", "id-1", 20);
        rejectedRetryAfter("typed");
        assertThat(output.getAll().split(LOG_LINE, -1)).hasSize(2);
    }
}
