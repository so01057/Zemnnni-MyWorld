package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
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

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Proxy;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.BiConsumer;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenCleanupOverlapTest
 * @작성일 : 2026-12-27
 * @설명 : 리프레시 토큰 정리 배치(T-135)가 전체 끊기, 갱신, 탈퇴와 겹치는 경우. 같은 시험을 메모리 DB(RefreshTokenCleanupSchedulerTest)와
 *        실제 PostgreSQL(RefreshTokenCleanupPostgresTest)에서 돌린다.
 *        @DataJpaTest가 시험마다 트랜잭션을 여므로 하위 클래스가 저마다 @Transactional(NOT_SUPPORTED)를 붙인다.
 */
@ExtendWith(OutputCaptureExtension.class)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, UserRowLock.class,
        UserWithdrawalService.class, RefreshTokenCleanupScheduler.class, RefreshTokenTransactionTest.TestBeans.class,
        RefreshTokenCleanupOverlapTest.HookBeans.class})
abstract class RefreshTokenCleanupOverlapTest {

    static final int EXPIRY_DAYS = 30;
    /* 겹친 쪽이 잠금을 기다리는 데까지 갈 시간 */
    private static final long OVERLAP_MS = 500;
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
    @Autowired RefreshTokenTransactionTest.MovingClock clock;

    @Autowired PlatformTransactionManager transactionManager;
    @Autowired RefreshTokenRepository refreshTokenRepository;
    @MockBean SystemSettingService settingService;
    @MockBean PasswordEncoder passwordEncoder;
    @MockBean StringRedisTemplate stringRedisTemplate;
    @MockBean UserRoleResolver userRoleResolver;
    @MockBean LogoutTimeRecorder logoutTimeRecorder;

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
        return authService.refresh(rawToken).refreshToken();
    }

    void assertRejected(final String rawToken, final AuthErrorCode expected) {
        assertThatThrownBy(() -> authService.refresh(rawToken))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    /* 저장소의 그 메서드가 처음 끝난 때에 work를 다른 스레드에서 돌린다. 끝까지 기다리거나, 겹친 채로 앞의 일을 이어 가게 한다 */
    private CompletableFuture<Void> during(final String repositoryMethod, final boolean untilDone, final Runnable work) {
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
}
