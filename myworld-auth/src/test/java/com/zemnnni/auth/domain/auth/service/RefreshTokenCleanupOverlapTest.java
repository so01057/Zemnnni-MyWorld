package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.RefreshTokenReusedException;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.dto.WithdrawalRequest;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.domain.user.service.LastAdminGuard;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.config.BeanPostProcessor;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Clock;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.BiConsumer;
import java.util.function.Consumer;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenCleanupOverlapTest
 * @작성일 : 2026-12-27
 * @설명 : 리프레시 토큰 정리 배치(T-135)가 전체 끊기, 갱신, 탈퇴와 겹치는 경우와 전체 끊기, 갱신, 탈퇴가 서로 겹치는 경우. 같은 시험을 메모리 DB(RefreshTokenCleanupSchedulerTest)와
 *        실제 PostgreSQL(RefreshTokenCleanupPostgresTest)에서 돌린다.
 *        @DataJpaTest가 시험마다 트랜잭션을 여므로 하위 클래스가 저마다 @Transactional(NOT_SUPPORTED)를 붙인다.
 */
@ExtendWith(OutputCaptureExtension.class)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, UserRowLock.class,
        UserWithdrawalService.class, LastAdminGuard.class, RefreshTokenCleanupScheduler.class, RefreshTokenTransactionTest.TestBeans.class,
        RefreshTokenCleanupOverlapTest.HookBeans.class})
abstract class RefreshTokenCleanupOverlapTest {

    static final int EXPIRY_DAYS = 30;
    /* 겹친 쪽이 잠금을 기다리는 데까지 갈 시간 */
    private static final long OVERLAP_MS = 500;
    private static final int ROUNDS = 40;
    static final BiConsumer<String, Object> NOTHING = (method, result) -> { };
    /* 저장소의 메서드가 끝날 때마다 메서드 이름과 결과를 받는다 */
    static final AtomicReference<BiConsumer<String, Object>> AFTER_REPOSITORY_CALL = new AtomicReference<>(NOTHING);

    @TestConfiguration
    static class HookBeans {
        @Bean
        static BeanPostProcessor repositoryHook() {
            return new BeanPostProcessor() {
                @Override
                public Object postProcessAfterInitialization(final Object bean, final String beanName) {
                    if (!(bean instanceof RefreshTokenRepository)) {
                        return bean;
                    }
                    return Proxy.newProxyInstance(RefreshTokenRepository.class.getClassLoader(),
                            new Class<?>[]{RefreshTokenRepository.class}, (proxy, method, args) -> {
                                try {
                                    final Object result = method.invoke(bean, args);
                                    AFTER_REPOSITORY_CALL.get().accept(method.getName(), result);
                                    return result;
                                } catch (InvocationTargetException e) {
                                    throw e.getCause();
                                }
                            });
                }
            };
        }
    }

    @Autowired RefreshTokenCleanupScheduler scheduler;
    @Autowired AuthService authService;
    @Autowired RefreshTokenService refreshTokenService;
    @Autowired UserWithdrawalService userWithdrawalService;
    @Autowired UserRepository userRepository;
    @Autowired UserRowLock userRowLock;
    @Autowired RefreshTokenTransactionTest.MovingClock clock;

    @Autowired PlatformTransactionManager transactionManager;
    @Autowired RefreshTokenRepository refreshTokenRepository;
    @MockBean SystemSettingService settingService;
    @MockBean PasswordEncoder passwordEncoder;
    @MockBean StringRedisTemplate stringRedisTemplate;
    @MockBean UserRoleResolver userRoleResolver;
    @MockBean LogoutTimeRecorder logoutTimeRecorder;
    @MockBean ApiKeyService apiKeyService;

    String userId;

    @BeforeEach
    void setUpUser() {
        AFTER_REPOSITORY_CALL.set(NOTHING);
        clock.reset();
        refreshTokenRepository.deleteAllInBatch();
        userRepository.deleteAllInBatch();
        given(settingService.getInt(anyString(), anyInt())).willReturn(EXPIRY_DAYS);
        given(userRoleResolver.resolvePrimaryRole(anyString())).willReturn("USER");
        userId = newUser("ACTIVE", YnUtils.Y);
    }

    String newUser(final String status, final String useYn) {
        return userRepository.save(User.builder()
                .id(UlidUtils.generate()).nickname("t135").status(status).useYn(useYn).build()).getId();
    }

    LocalDateTime now() {
        return LocalDateTime.now(clock);
    }

    RefreshToken token(final String owner, final LocalDateTime expiresDt, final String revokedYn) {
        final String id = UlidUtils.generate();
        return RefreshToken.builder().id(id).userId(owner).tokenHash("made-up-" + id)
                .expiresDt(expiresDt).absoluteExpiresDt(now().plusDays(60)).revokedYn(revokedYn).build();
    }

    String saved(final RefreshToken token) {
        return refreshTokenRepository.save(token).getId();
    }

    void plusDays(final long days) {
        clock.plusSeconds(days * 24 * 60 * 60);
    }

    String refresh(final String rawToken) {
        return refreshTokenService.rotate(rawToken).rawToken();
    }

    void assertRejected(final String rawToken, final AuthErrorCode expected) {
        assertThatThrownBy(() -> refreshTokenService.rotate(rawToken))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    /* 저장소의 그 메서드가 처음 끝난 때에 work를 다른 스레드에서 돌린다. 끝까지 기다리거나, 겹친 채로 앞의 일을 이어 가게 한다 */
    private CompletableFuture<Void> during(final String repositoryMethod, final boolean untilDone, final Runnable work) {
        return during(repositoryMethod, untilDone, work, () -> { });
    }

    /* 앞의 일을 이어 가기 직전에 beforeContinuing을 돌린다 */
    private CompletableFuture<Void> during(final String repositoryMethod, final boolean untilDone, final Runnable work,
                                           final Runnable beforeContinuing) {
        final CompletableFuture<Void> done = new CompletableFuture<>();
        AFTER_REPOSITORY_CALL.set((method, result) -> {
            if (!method.equals(repositoryMethod)) {
                return;
            }
            AFTER_REPOSITORY_CALL.set(NOTHING);
            final CompletableFuture<Void> running = CompletableFuture.runAsync(work);
            running.whenComplete((ignored, failure) -> {
                if (failure == null) {
                    done.complete(null);
                } else {
                    done.completeExceptionally(failure);
                }
            });
            if (untilDone) {
                running.join();
            } else {
                sleep();
            }
            beforeContinuing.run();
        });
        return done;
    }

    private static void sleep() {
        try {
            Thread.sleep(OVERLAP_MS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private static void assertDone(final CompletableFuture<Void> work) {
        assertThat(work).succeedsWithin(Duration.ofSeconds(30));
    }

    private void withdrawKeepingToken() {
        final User user = userRepository.findById(userId).orElseThrow();
        user.setStatus(UserWithdrawalService.STATUS_DELETED);
        user.setUseYn(YnUtils.N);
        userRepository.save(user);
    }

    @Test
    @DisplayName("배치와 전체 끊기가 겹쳐도 둘 다 끝난다")
    void cleanupDuringRevokeAll() {
        saved(token(userId, now().minusDays(8), YnUtils.N));
        String raw = refreshTokenService.issue(userId);
        CompletableFuture<Void> cleanup = during("findAllByUserIdAndRevokedYn", true, scheduler::deleteOldTokens);

        authService.logout(userId, raw);

        assertDone(cleanup);
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
        assertRejected(raw, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("배치와 탈퇴가 겹쳐도 둘 다 끝나고 그 사용자의 토큰이 남지 않는다")
    void withdrawalDuringCleanup() {
        saved(token(userId, now().minusDays(8), YnUtils.N));
        refreshTokenService.issue(userId);
        CompletableFuture<Void> withdrawal = during("lockIdsExpiredBefore", false, () -> userWithdrawalService.withdraw(userId));

        scheduler.deleteOldTokens();

        assertDone(withdrawal);
        assertThat(refreshTokenRepository.count()).isZero();
        assertThat(userRepository.findById(userId).orElseThrow().getStatus()).isEqualTo(UserWithdrawalService.STATUS_DELETED);
    }

    @Test
    @DisplayName("배치가 탈퇴한 사용자의 토큰을 지우는 사이에 옛 쿠키로 로그아웃이 와도 둘 다 끝난다")
    void logoutDuringCleanupOfWithdrawnUser() {
        String raw = refreshTokenService.issue(userId);
        withdrawKeepingToken();
        CompletableFuture<Void> logout = during("lockIdsByUserIds", false, () -> authService.logout(null, raw));

        scheduler.deleteOldTokens();

        assertDone(logout);
        assertThat(refreshTokenRepository.count()).isZero();
    }

    @Test
    @DisplayName("배치가 탈퇴한 사용자의 토큰을 지우는 사이에 옛 쿠키로 갱신이 오면 401이다")
    void refreshDuringCleanupOfWithdrawnUser() {
        String raw = refreshTokenService.issue(userId);
        withdrawKeepingToken();
        CompletableFuture<Void> refresh = during("lockIdsByUserIds", false,
                () -> assertRejected(raw, AuthErrorCode.SESSION_INVALID));

        scheduler.deleteOldTokens();

        assertDone(refresh);
        assertThat(refreshTokenRepository.count()).isZero();
    }

    @Test
    @DisplayName("탈퇴한 사용자의 옛 쿠키로 로그아웃하는 사이에 배치가 돌면 그 사용자를 건너뛰고 다음 회차에 지운다")
    void cleanupDuringLogoutOfWithdrawnUser() {
        String raw = refreshTokenService.issue(userId);
        withdrawKeepingToken();
        CompletableFuture<Void> cleanup = during("findAllByUserIdAndRevokedYn", true, scheduler::deleteOldTokens);

        authService.logout(null, raw);

        assertDone(cleanup);
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
        scheduler.deleteOldTokens();
        assertThat(refreshTokenRepository.count()).isZero();
    }

    /* 다른 서버의 시계. 만료와 유예의 앞뒤를 본다 */
    private static final Duration OTHER_CLOCK_OFFSET = Duration.ofSeconds(2);

    private void onOtherServer(final Consumer<RefreshTokenService> work) {
        final RefreshTokenService other = new RefreshTokenService(refreshTokenRepository, settingService,
                Clock.offset(clock, OTHER_CLOCK_OFFSET), userRowLock);
        new TransactionTemplate(transactionManager).executeWithoutResult(tx -> work.accept(other));
    }

    /* 만료까지 seconds초 남은 토큰 */
    private String issueExpiringIn(final long seconds) {
        final String raw = refreshTokenService.issue(userId);
        clock.plusSeconds(Duration.ofDays(EXPIRY_DAYS).toSeconds() - seconds);
        return raw;
    }

    private void assertWithdrawnWithoutTokens(final String withdrawnId) {
        assertThat(refreshTokenRepository.findAll()).filteredOn(token -> token.getUserId().equals(withdrawnId)).isEmpty();
        assertThat(userRepository.findById(withdrawnId).orElseThrow().getStatus()).isEqualTo(UserWithdrawalService.STATUS_DELETED);
    }

    @Test
    @DisplayName("탈퇴한 사용자의 토큰은 갱신과 겹쳐도 남지 않고 갱신은 401이다")
    void withdrawalAndRejectedRefresh() {
        String raw = refreshTokenService.issue(userId);
        CompletableFuture<Void> refresh = during("deleteAllByUserId", false,
                () -> assertRejected(raw, AuthErrorCode.SESSION_INVALID));

        userWithdrawalService.withdraw(userId);

        assertDone(refresh);
        assertWithdrawnWithoutTokens(userId);
    }

    @Test
    @DisplayName("탈퇴와 갱신이 겹쳐도 둘 다 끝나고 토큰이 남지 않는다")
    void withdrawalAndRefresh() {
        String raw = refreshTokenService.issue(userId);
        CompletableFuture<Void> withdrawal = during("lockUserByTokenHash", false, () -> userWithdrawalService.withdraw(userId));

        String next = refresh(raw);

        assertDone(withdrawal);
        assertWithdrawnWithoutTokens(userId);
        assertRejected(next, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("탈퇴와 로그아웃이 겹쳐도 둘 다 끝나고 토큰이 남지 않는다")
    void withdrawalAndLogout() {
        String raw = refreshTokenService.issue(userId);
        CompletableFuture<Void> logout = during("deleteAllByUserId", false, () -> authService.logout(null, raw));

        userWithdrawalService.withdraw(userId);

        assertDone(logout);
        assertWithdrawnWithoutTokens(userId);
    }

    @Test
    @DisplayName("탈퇴와 전체 끊기가 겹쳐도 둘 다 끝나고 토큰이 남지 않는다")
    void withdrawalAndRevokeAll() {
        refreshTokenService.issue(userId);
        CompletableFuture<Void> revokeAll = during("deleteAllByUserId", false, () -> refreshTokenService.revokeAllForUser(userId));

        userWithdrawalService.withdraw(userId);

        assertDone(revokeAll);
        assertWithdrawnWithoutTokens(userId);
    }

    @Test
    @DisplayName("전체 끊기와 탈퇴가 함께 와도 둘 다 끝나고 토큰이 남지 않는다")
    void revokeAllAndWithdrawal() {
        refreshTokenService.issue(userId);
        CompletableFuture<Void> withdrawal = during("lockUser", false, () -> userWithdrawalService.withdraw(userId));

        refreshTokenService.revokeAllForUser(userId);

        assertDone(withdrawal);
        assertWithdrawnWithoutTokens(userId);
    }

    @Test
    @DisplayName("본인 탈퇴가 두 번 와도 한 번만 처리한다")
    void selfWithdrawalTwice() {
        refreshTokenService.issue(userId);
        CompletableFuture<Void> second = during("deleteAllByUserId", false,
                () -> userWithdrawalService.withdrawSelf(userId, new WithdrawalRequest(null, "탈퇴")));

        userWithdrawalService.withdrawSelf(userId, new WithdrawalRequest(null, "탈퇴"));

        assertDone(second);
        assertWithdrawnWithoutTokens(userId);
        verify(logoutTimeRecorder, times(1)).record(userId);
    }

    @Test
    @DisplayName("탈퇴, 갱신, 로그아웃이 여러 번 겹쳐도 정해진 답으로 끝나고 토큰이 남지 않는다")
    void withdrawalRefreshLogoutTogether() throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(3);
        try {
            for (int round = 0; round < ROUNDS; round++) {
                String id = newUser("ACTIVE", YnUtils.Y);
                String raw = refreshTokenService.issue(id);
                CyclicBarrier barrier = new CyclicBarrier(3);
                List<Runnable> works = List.of(() -> userWithdrawalService.withdraw(id), () -> authService.logout(id, raw),
                        () -> {
                            try {
                                refresh(raw);
                            } catch (ZemnnniException e) {
                                assertThat(e.getErrorCode()).isEqualTo(AuthErrorCode.SESSION_INVALID);
                            }
                        });
                List<Future<?>> running = new ArrayList<>();
                for (Runnable work : works) {
                    running.add(pool.submit(() -> {
                        barrier.await(10, TimeUnit.SECONDS);
                        work.run();
                        return null;
                    }));
                }
                for (Future<?> work : running) {
                    work.get(30, TimeUnit.SECONDS);
                }
                assertWithdrawnWithoutTokens(id);
            }
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("전체 끊기 뒤에는 만료를 앞뒀던 토큰도 새 토큰을 받지 못한다")
    void revokeAllCoversTokenNearExpiry() {
        String raw = issueExpiringIn(1);
        CompletableFuture<Void> refresh = during("lockUser", false, () -> assertRejected(raw, AuthErrorCode.SESSION_INVALID),
                () -> clock.plusSeconds(OTHER_CLOCK_OFFSET.toSeconds()));

        refreshTokenService.revokeAllForUser(userId);

        assertDone(refresh);
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
    }

    @Test
    @DisplayName("막 만료된 토큰은 전체 끊기와 겹쳐도 만료로 거절한다")
    void justExpiredTokenIsRejected() {
        String raw = issueExpiringIn(-1);
        CompletableFuture<Void> refresh = during("lockUser", false, () -> assertRejected(raw, AuthErrorCode.SESSION_EXPIRED));

        refreshTokenService.revokeAllForUser(userId);

        assertDone(refresh);
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
    }

    @Test
    @DisplayName("다른 서버가 전체를 끊어도 만료를 앞둔 토큰은 새 토큰을 받지 못한다")
    void revokeAllOnOtherServerCoversTokenNearExpiry() {
        String raw = issueExpiringIn(1);

        onOtherServer(server -> server.revokeAllForUser(userId));

        assertRejected(raw, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("다른 서버가 전체를 끊어도 옛 토큰의 유예가 끝난다")
    void revokeAllOnOtherServerEndsGrace() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(29);

        onOtherServer(server -> server.revokeAllForUser(userId));

        assertRejected(first, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("다른 서버가 재사용을 감지해도 만료를 앞둔 토큰까지 끊는다")
    void reuseOnOtherServerCoversTokenNearExpiry() {
        String nearExpiry = refreshTokenService.issue(userId);
        plusDays(EXPIRY_DAYS - 1);
        RefreshToken rotated = token(userId, now().plusDays(10), YnUtils.Y);
        rotated.setRotatedDt(now());
        String reused = "made-up-reused";
        rotated.setTokenHash(sha256(reused));
        saved(rotated);
        clock.plusSeconds(Duration.ofDays(1).toSeconds() - 1);

        onOtherServer(server -> assertThatThrownBy(() -> server.rotate(reused)).isInstanceOf(RefreshTokenReusedException.class));

        assertRejected(nearExpiry, AuthErrorCode.SESSION_INVALID);
    }

    private static String sha256(final String value) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(value.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }
}
