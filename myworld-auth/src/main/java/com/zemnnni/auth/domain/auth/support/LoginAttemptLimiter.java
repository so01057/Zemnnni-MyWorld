/**
 * @작성자 : zemnnni
 * @파일명 : LoginAttemptLimiter
 * @작성일 : 2026-12-27
 * @설명 : 한 아이디로 비밀번호를 잇달아 틀리면 잠시 받지 않는다(T-113). 비밀번호를 견주기 전에 자리를 잡고(begin), 견준 결과를 적는다.
 *        받은 아이디의 앞뒤 공백을 떼고 소문자로 맞춘 값으로 센다. 계정을 찾기 전에 판단하므로 있는 아이디와 없는 아이디의 답과 걸리는 시간이 같다.
 *        메모리 저장소라 auth 인스턴스가 하나일 때만 맞고, auth를 다시 켜면 0부터 센다.
 */
package com.zemnnni.auth.domain.auth.support;

import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.stream.Collectors;

@Slf4j
@Component
public class LoginAttemptLimiter {

    public static final int MAX_FAILURES = 20;
    public static final Duration WINDOW = Duration.ofMinutes(15);
    static final int MAX_ENTRIES = 50_000;
    /* 상한에 닿아 새 아이디를 받지 못할 때와, 견주는 중인 요청이 자리를 다 쓰고 있을 때 알려 주는 시간 */
    static final long FULL_RETRY_AFTER_SECONDS = 60;
    static final long BUSY_RETRY_AFTER_SECONDS = 1;
    private static final Duration FULL_PURGE_INTERVAL = Duration.ofSeconds(1);

    private final Map<String, Entry> entries = new HashMap<>();
    private final Clock clock;
    private final int maxEntries;
    private Instant lastFullPurgeAt = Instant.MIN;
    private Instant lastFullLoggedAt = Instant.MIN;

    public LoginAttemptLimiter() {
        this(Clock.systemUTC(), MAX_ENTRIES);
    }

    public LoginAttemptLimiter(final Clock clock, final int maxEntries) {
        this.clock = clock;
        this.maxEntries = maxEntries;
    }

    /* 틀린 시각과 그때 찾은 계정(없으면 null) */
    private record Failure(Instant at, String userId) {
    }

    private static final class Entry {
        private final Deque<Failure> failures = new ArrayDeque<>();
        private int inProgress;
        private Instant loggedAt = Instant.MIN;
    }

    /**
     * 비밀번호를 견주기 전에 자리를 하나 잡는다. 자리가 없으면 TooManyLoginAttemptsException(429)을 던진다.
     * 돌려받은 Attempt는 반드시 닫는다. 결과를 적지 않고 닫으면 세지 않은 것으로 돌아간다.
     */
    public synchronized Attempt begin(final String loginId) {
        final String key = normalize(loginId);
        final Instant now = clock.instant();
        Entry entry = entries.get(key);
        if (entry == null) {
            requireRoom(now);
            entry = new Entry();
            entries.put(key, entry);
        }
        dropExpired(entry, now);
        if (entry.failures.size() + entry.inProgress >= MAX_FAILURES) {
            logLimited(entry, now);
            throw new TooManyLoginAttemptsException(retryAfterSeconds(entry, now));
        }
        entry.inProgress++;
        return new Attempt(key, entry);
    }

    /* 비밀번호를 견주는 일 하나 */
    public final class Attempt implements AutoCloseable {
        private final String key;
        private final Entry entry;
        private boolean finished;

        private Attempt(final String key, final Entry entry) {
            this.key = key;
            this.entry = entry;
        }

        /* 찾은 계정이 없으면 userId는 null */
        public void failed(final String userId) {
            synchronized (LoginAttemptLimiter.this) {
                if (finish()) {
                    entry.failures.addLast(new Failure(clock.instant(), userId));
                }
            }
        }

        /* 이 계정의 실패를 0으로 돌린다. 대소문자만 다른 다른 계정의 실패는 남긴다 */
        public void succeeded(final String userId) {
            synchronized (LoginAttemptLimiter.this) {
                if (finish()) {
                    entry.failures.removeIf(failure -> failure.userId() == null || failure.userId().equals(userId));
                    removeIfIdle();
                }
            }
        }

        @Override
        public void close() {
            synchronized (LoginAttemptLimiter.this) {
                if (finish()) {
                    removeIfIdle();
                }
            }
        }

        private boolean finish() {
            if (finished) {
                return false;
            }
            finished = true;
            entry.inProgress--;
            return true;
        }

        private void removeIfIdle() {
            if (isIdle(entry, clock.instant())) {
                entries.remove(key, entry);
            }
        }
    }

    /* 더 셀 것이 없는 아이디를 치운다. Spring의 공유 스케줄러에서 돈다 */
    @Scheduled(fixedDelay = 60_000)
    public synchronized void purgeExpired() {
        final Instant now = clock.instant();
        entries.values().removeIf(entry -> {
            dropExpired(entry, now);
            return isIdle(entry, now);
        });
    }

    synchronized int size() {
        return entries.size();
    }

    static String normalize(final String loginId) {
        return loginId.strip().toLowerCase(Locale.ROOT);
    }

    /* 상한에 닿으면 끝난 것만 치운다. 세고 있는 아이디는 밀어내지 않고, 그래도 차 있으면 새 아이디를 받지 않는다 */
    private void requireRoom(final Instant now) {
        if (entries.size() < maxEntries) {
            return;
        }
        if (isPast(lastFullPurgeAt, FULL_PURGE_INTERVAL, now)) {
            lastFullPurgeAt = now;
            purgeExpired();
        }
        if (entries.size() < maxEntries) {
            return;
        }
        if (isPast(lastFullLoggedAt, WINDOW, now)) {
            lastFullLoggedAt = now;
            log.warn("[LoginAttemptLimiter] 세는 아이디가 상한({})에 닿아 새 아이디의 로그인을 잠시 받지 않음", maxEntries);
        }
        throw new TooManyLoginAttemptsException(FULL_RETRY_AFTER_SECONDS);
    }

    private static void dropExpired(final Entry entry, final Instant now) {
        while (!entry.failures.isEmpty() && isPast(entry.failures.peekFirst().at(), WINDOW, now)) {
            entry.failures.removeFirst();
        }
    }

    /* 로그를 남긴 지 15분이 안 된 아이디는 실패가 없어도 남겨 둔다. 치우면 같은 아이디의 줄이 다시 남는다 */
    private static boolean isIdle(final Entry entry, final Instant now) {
        return entry.failures.isEmpty() && entry.inProgress == 0 && isPast(entry.loggedAt, WINDOW, now);
    }

    private static boolean isPast(final Instant since, final Duration duration, final Instant now) {
        return since.equals(Instant.MIN) || !since.plus(duration).isAfter(now);
    }

    private static long retryAfterSeconds(final Entry entry, final Instant now) {
        if (entry.failures.size() < MAX_FAILURES) {
            return BUSY_RETRY_AFTER_SECONDS;
        }
        final Duration left = Duration.between(now, entry.failures.peekFirst().at().plus(WINDOW));
        return Math.max(1, left.plusMillis(999).toSeconds());
    }

    /* 넣은 아이디는 적지 않는다. 찾은 계정이 있을 때만 그 userId를 적는다 */
    private static void logLimited(final Entry entry, final Instant now) {
        if (!isPast(entry.loggedAt, WINDOW, now)) {
            return;
        }
        entry.loggedAt = now;
        final String userIds = entry.failures.stream().map(Failure::userId).filter(Objects::nonNull).distinct()
                .collect(Collectors.joining(","));
        log.warn("[LoginAttemptLimiter] 로그인을 잇달아 틀려 잠시 받지 않음 - userId: {}", userIds.isEmpty() ? "없음" : userIds);
    }
}
