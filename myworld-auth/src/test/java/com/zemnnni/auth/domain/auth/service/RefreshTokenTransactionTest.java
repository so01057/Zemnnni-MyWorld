package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.Callable;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenTransactionTest
 * @작성일 : 2026-12-25
 * @설명 : 리프레시 토큰의 갱신·끊기를 실제 트랜잭션 경계로 본다(T-75). 메모리 DB(H2)에 실제 저장소와
 *        AuthService·RefreshTokenService를 올리고, 테스트 자체는 트랜잭션 없이 돌려 서비스가 여는 트랜잭션이 그대로 커밋·롤백되게 한다.
 *        커넥션은 작은 풀(4개)에서 빌려, 요청 하나가 커넥션을 하나만 쓰는지도 함께 본다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t75tx;DB_CLOSE_DELAY=-1;LOCK_TIMEOUT=10000",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password=",
        "spring.datasource.hikari.maximum-pool-size=4",
        "spring.datasource.hikari.connection-timeout=5000"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, UserRowLock.class,
        RefreshTokenTransactionTest.TestBeans.class})
class RefreshTokenTransactionTest {

    private static final LocalDateTime START = LocalDateTime.of(2026, 12, 25, 12, 0);
    private static final long RESUME_WINDOW_SECONDS = 600;
    private static final int ROUNDS = 40;
    private static final int REUSE_CALLERS = 24;
    private static final long OTHER_USER_REFRESH_LIMIT_MS = 3000;

    static final class MovingClock extends Clock {
        private final AtomicReference<LocalDateTime> now = new AtomicReference<>(START);

        void reset() {
            now.set(START);
        }

        void plusSeconds(final long seconds) {
            now.updateAndGet(current -> current.plusSeconds(seconds));
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return now.get().toInstant(ZoneOffset.UTC);
        }
    }

    @TestConfiguration
    static class TestBeans {
        @Bean
        MovingClock clock() {
            return new MovingClock();
        }
    }

    @Autowired private AuthService authService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private UserRepository userRepository;
    @Autowired private MovingClock clock;

    @MockBean private SystemSettingService settingService;
    @MockBean private PasswordEncoder passwordEncoder;
    @MockBean private StringRedisTemplate stringRedisTemplate;
    @MockBean private UserRoleResolver userRoleResolver;
    @MockBean private LogoutTimeRecorder logoutTimeRecorder;

    private final ExecutorService pool = Executors.newFixedThreadPool(2);
    private String userId;

    @BeforeEach
    void setUp() {
        clock.reset();
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(userRoleResolver.resolvePrimaryRole(anyString())).willReturn("USER");
        userId = newUser("t75");
    }

    private String newUser(final String nickname) {
        return userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .nickname(nickname)
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .build()).getId();
    }

    @AfterEach
    void tearDown() {
        pool.shutdownNow();
    }

    private int liveTokenCount() {
        return liveTokenCount(userId);
    }

    private int liveTokenCount(final String ownerId) {
        return refreshTokenRepository.findAllByUserIdAndRevokedYn(ownerId, YnUtils.N).size();
    }

    @Test
    @DisplayName("살아 있는 쿠키만으로 로그아웃하면 토큰이 모두 끊기고 로그아웃 시각이 적힌다")
    void logoutByLiveCookieRecordsLogoutTime() {
        String raw = refreshTokenService.issue(userId);
        refreshTokenService.issue(userId);

        authService.logout(null, raw);

        assertThat(liveTokenCount()).isZero();
        verify(logoutTimeRecorder).record(userId);
    }

    @Test
    @DisplayName("쿠키만으로 한 로그아웃도 로그아웃 시각을 적지 못하면 토큰을 끊지 않는다")
    void logoutByCookieRollsBackWhenLogoutTimeIsNotRecorded() {
        String raw = refreshTokenService.issue(userId);
        doThrow(new IllegalStateException("made-up")).when(logoutTimeRecorder).record(userId);

        assertThatThrownBy(() -> authService.logout(null, raw)).hasMessage("made-up");

        assertThat(liveTokenCount()).isEqualTo(1);
    }

    @Test
    @DisplayName("끊긴 쿠키, 모르는 값, 빈 값만으로 한 로그아웃은 아무것도 바꾸지 않는다")
    void logoutByUnusableCookieChangesNothing() {
        String revoked = refreshTokenService.issue(userId);
        refreshTokenService.revokeAllForUser(userId);
        refreshTokenService.issue(userId);

        authService.logout(null, revoked);
        authService.logout(null, "made-up");
        authService.logout(null, " ");
        authService.logout(null, null);

        assertThat(liveTokenCount()).isEqualTo(1);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("만료된 쿠키만으로 한 로그아웃은 아무것도 바꾸지 않는다")
    void logoutByExpiredCookieChangesNothing() {
        String expired = refreshTokenService.issue(userId);
        clock.plusSeconds(Duration.ofDays(30).toSeconds() + 1);
        refreshTokenService.issue(userId);

        authService.logout(null, expired);

        assertThat(liveTokenCount()).isEqualTo(2);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("갱신으로 바뀐 쿠키는 29초 뒤에는 로그아웃 처리된다")
    void logoutByRotatedCookieWithinGrace() {
        String rotated = refreshTokenService.issue(userId);
        authService.refresh(rotated);
        clock.plusSeconds(29);

        authService.logout(null, rotated);

        assertThat(liveTokenCount()).isZero();
        verify(logoutTimeRecorder).record(userId);
    }

    @Test
    @DisplayName("갱신으로 바뀐 지 10분이 된 쿠키로는 아무것도 바꾸지 않는다")
    void logoutByRotatedCookieAfterResumeWindowChangesNothing() {
        String rotated = refreshTokenService.issue(userId);
        authService.refresh(rotated);
        clock.plusSeconds(RESUME_WINDOW_SECONDS);

        authService.logout(null, rotated);

        assertThat(liveTokenCount()).isEqualTo(1);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("갱신으로 바뀐 지 30초 안이어도 로그아웃으로 끊긴 쿠키로는 아무것도 바꾸지 않는다")
    void logoutByCookieRevokedDuringGraceChangesNothing() {
        String rotated = refreshTokenService.issue(userId);
        authService.refresh(rotated);
        refreshTokenService.revokeAllForUser(userId);
        refreshTokenService.issue(userId);
        clock.plusSeconds(5);

        authService.logout(null, rotated);

        assertThat(liveTokenCount()).isEqualTo(1);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("살아 있다고 본 뒤 잠그기 전에 끊긴 토큰이면 아무것도 바꾸지 않는다")
    void ownerIsCheckedAgainAfterLock() {
        RefreshTokenService.LiveTokenOwner owner = refreshTokenService.findLiveOwner(refreshTokenService.issue(userId)).orElseThrow();
        refreshTokenService.revokeAllForUser(userId);
        refreshTokenService.issue(userId);

        refreshTokenService.revokeAllForOwner(owner, AuthService.LOGOUT_LOCK_WAIT_LIMIT_MS, () -> logoutTimeRecorder.record(userId));

        assertThat(liveTokenCount()).isEqualTo(1);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("로그아웃은 같은 사용자를 한 번만 처리한다")
    void logoutOfSameUserIsDoneOnce() {
        String raw = refreshTokenService.issue(userId);

        authService.logout(userId, raw);

        assertThat(liveTokenCount()).isZero();
        verify(logoutTimeRecorder, times(1)).record(anyString());
    }

    @Test
    @DisplayName("로그아웃하면 그 브라우저의 로그인이 모두 끝난다")
    void logoutEndsEveryLoginOfTheBrowser() {
        String otherUserId = newUser("t94-other");
        refreshTokenService.issue(userId);
        String cookie = refreshTokenService.issue(otherUserId);

        authService.logout(userId, cookie);

        assertThat(liveTokenCount()).isZero();
        assertThat(liveTokenCount(otherUserId)).isZero();
        verify(logoutTimeRecorder).record(userId);
        verify(logoutTimeRecorder).record(otherUserId);
    }

    @Test
    @DisplayName("끊긴 쿠키로는 다른 로그인을 끝내지 않는다")
    void logoutLeavesOwnerOfRevokedCookieAlone() {
        String otherUserId = newUser("t94-other");
        refreshTokenService.issue(userId);
        String revoked = refreshTokenService.issue(otherUserId);
        refreshTokenService.revokeAllForUser(otherUserId);
        refreshTokenService.issue(otherUserId);

        authService.logout(userId, revoked);

        assertThat(liveTokenCount()).isZero();
        assertThat(liveTokenCount(otherUserId)).isEqualTo(1);
        verify(logoutTimeRecorder).record(userId);
        verify(logoutTimeRecorder, never()).record(otherUserId);
    }

    private void assertRefreshRejected(final String rawToken, final AuthErrorCode expected) {
        assertThatThrownBy(() -> authService.refresh(rawToken))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
        assertThat(expected.getStatus().value()).isEqualTo(401);
    }

    /* 갱신 결과: 새 토큰 원문, 거절됐으면 비어 있음(거절 코드는 AUTH003만 허용) */
    private Optional<String> refreshOrRejected(final String rawToken) {
        try {
            return Optional.of(authService.refresh(rawToken).refreshToken());
        } catch (ZemnnniException e) {
            assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.SESSION_INVALID);
            return Optional.empty();
        }
    }

    private <T> Callable<T> together(final CyclicBarrier barrier, final Callable<T> work) {
        return () -> {
            barrier.await(10, TimeUnit.SECONDS);
            return work.call();
        };
    }

    @Test
    @DisplayName("재사용 감지로 401을 낸 뒤 그 사용자의 살아 있는 토큰이 남지 않는다")
    void reuseDetectionRevocationIsCommitted() {
        String first = refreshTokenService.issue(userId);
        String second = authService.refresh(first).refreshToken();
        String otherLogin = refreshTokenService.issue(userId);
        assertThat(liveTokenCount()).isEqualTo(2);

        clock.plusSeconds(RESUME_WINDOW_SECONDS);
        assertRefreshRejected(first, AuthErrorCode.REFRESH_TOKEN_REUSED);

        assertThat(liveTokenCount()).isZero();
        assertRefreshRejected(second, AuthErrorCode.SESSION_INVALID);
        assertRefreshRejected(otherLogin, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("갱신과 로그아웃이 겹쳐도 끝난 뒤 살아 있는 토큰이 남지 않는다")
    void refreshAndLogoutTogetherLeaveNoLiveToken() throws Exception {
        for (int round = 0; round < ROUNDS; round++) {
            String raw = refreshTokenService.issue(userId);
            CyclicBarrier barrier = new CyclicBarrier(2);

            Future<Optional<String>> refresh = pool.submit(together(barrier, () -> refreshOrRejected(raw)));
            Future<Void> logout = pool.submit(together(barrier, () -> {
                authService.logout(null, raw);
                return null;
            }));
            Optional<String> refreshed = refresh.get(30, TimeUnit.SECONDS);
            logout.get(30, TimeUnit.SECONDS);

            assertThat(liveTokenCount()).as("round %d", round).isZero();
            assertRefreshRejected(raw, AuthErrorCode.SESSION_INVALID);
            refreshed.ifPresent(next -> assertRefreshRejected(next, AuthErrorCode.SESSION_INVALID));
        }
    }

    @Test
    @DisplayName("같은 토큰으로 동시에 갱신하면 둘 다 새 토큰을 받는다")
    void concurrentRefreshesBothSucceed() throws Exception {
        for (int round = 0; round < ROUNDS; round++) {
            String raw = refreshTokenService.issue(userId);
            CyclicBarrier barrier = new CyclicBarrier(2);

            Future<String> one = pool.submit(together(barrier, () -> authService.refresh(raw).refreshToken()));
            Future<String> two = pool.submit(together(barrier, () -> authService.refresh(raw).refreshToken()));

            assertThat(one.get(30, TimeUnit.SECONDS)).isNotBlank().isNotEqualTo(two.get(30, TimeUnit.SECONDS));
            assertThat(liveTokenCount()).as("round %d", round).isEqualTo(2);
            refreshTokenService.revokeAllForUser(userId);
        }
    }

    @Test
    @DisplayName("같은 옛 토큰이 한꺼번에 다시 들어와도 모두 401로 끝나고 다른 사용자의 갱신은 제때 끝난다")
    void concurrentReuseAllRejectedWithoutDelayingOtherUsers() throws Exception {
        String first = refreshTokenService.issue(userId);
        authService.refresh(first);
        refreshTokenService.issue(userId);
        String otherUserId = newUser("t75-other");
        String otherRaw = refreshTokenService.issue(otherUserId);
        clock.plusSeconds(RESUME_WINDOW_SECONDS);

        ExecutorService callers = Executors.newFixedThreadPool(REUSE_CALLERS + 1);
        try {
            CyclicBarrier barrier = new CyclicBarrier(REUSE_CALLERS + 1);
            List<Future<Integer>> reused = new ArrayList<>();
            for (int i = 0; i < REUSE_CALLERS; i++) {
                reused.add(callers.submit(together(barrier, () -> {
                    try {
                        authService.refresh(first);
                        return 200;
                    } catch (ZemnnniException e) {
                        return e.getErrorCode().getStatus().value();
                    } catch (RuntimeException e) {
                        return 500;
                    }
                })));
            }
            Future<Long> other = callers.submit(together(barrier, () -> {
                long startedAt = System.nanoTime();
                assertThat(authService.refresh(otherRaw).refreshToken()).isNotBlank();
                return TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt);
            }));

            assertThat(other.get(60, TimeUnit.SECONDS)).isLessThan(OTHER_USER_REFRESH_LIMIT_MS);
            for (Future<Integer> status : reused) {
                assertThat(status.get(60, TimeUnit.SECONDS)).isEqualTo(401);
            }
        } finally {
            callers.shutdownNow();
        }

        assertThat(liveTokenCount()).isZero();
        assertRefreshRejected(first, AuthErrorCode.REFRESH_TOKEN_REUSED);
        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(otherUserId, YnUtils.N)).hasSize(1);
    }
}
