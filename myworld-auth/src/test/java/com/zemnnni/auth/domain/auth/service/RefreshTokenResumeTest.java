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
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

import java.time.Duration;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenResumeTest
 * @작성일 : 2026-12-27
 * @설명 : 답을 받지 못한 갱신을 이어 가는 규칙(T-134)을 메모리 DB(H2)의 실제 저장소, 실제 트랜잭션과 움직이는 시계로 본다.
 */
@ExtendWith(OutputCaptureExtension.class)
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t134resume;DB_CLOSE_DELAY=-1;LOCK_TIMEOUT=10000",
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
class RefreshTokenResumeTest {

    private static final int APPS = 4;
    private static final int ROUNDS = 20;

    @Autowired private AuthService authService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private UserRepository userRepository;
    @Autowired private PlatformTransactionManager transactionManager;
    @Autowired private RefreshTokenTransactionTest.MovingClock clock;

    @MockBean private SystemSettingService settingService;
    @MockBean private PasswordEncoder passwordEncoder;
    @MockBean private StringRedisTemplate stringRedisTemplate;
    @MockBean private UserRoleResolver userRoleResolver;
    @MockBean private LogoutTimeRecorder logoutTimeRecorder;

    private String userId;

    @BeforeEach
    void setUp() {
        clock.reset();
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(userRoleResolver.resolvePrimaryRole(anyString())).willReturn("USER");
        userId = userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .nickname("t134")
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .build()).getId();
    }

    private String refresh(final String rawToken) {
        return authService.refresh(rawToken).refreshToken();
    }

    private void assertRejected(final String rawToken, final AuthErrorCode expected) {
        assertThatThrownBy(() -> authService.refresh(rawToken))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
        assertThat(expected.getStatus().value()).isEqualTo(401);
    }

    private void assertAllRevokedBy(final String rawToken) {
        assertRejected(rawToken, AuthErrorCode.REFRESH_TOKEN_REUSED);
        assertThat(live()).isEmpty();
    }

    private List<RefreshToken> live() {
        return refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N);
    }

    @ParameterizedTest(name = "{0}초 뒤")
    @ValueSource(longs = {30, 60, 540, 599})
    @DisplayName("답을 받지 못한 갱신은 10분 안에 돌아오면 이어 간다")
    void resumesWithinWindow(final long seconds) {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(seconds);

        String resumed = refresh(first);

        assertThat(live()).hasSize(1);
        assertThat(refresh(resumed)).isNotBlank();
    }

    @ParameterizedTest(name = "{0}초 뒤")
    @ValueSource(longs = {600, 660})
    @DisplayName("10분이 지나 돌아오면 전체를 끊는다")
    void revokesAllAfterWindow(final long seconds) {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        refreshTokenService.issue(userId);
        clock.plusSeconds(seconds);

        assertAllRevokedBy(first);
    }

    @Test
    @DisplayName("유예 안에서 두 번 처리되고 답을 모두 받지 못했어도 이어 가고, 쓰이지 않은 둘은 버린다")
    void resumesAfterTwoLostAnswers() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(5);
        refresh(first);
        clock.plusSeconds(60);

        String resumed = refresh(first);

        assertThat(live()).hasSize(1);
        assertThat(refresh(resumed)).isNotBlank();
    }

    @Test
    @DisplayName("유예 안에서 나온 둘 가운데 하나가 이미 쓰였으면 옛 토큰은 전체를 끊는다")
    void doesNotResumeWhenOneOfNewTokensWasUsed() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        String used = refresh(first);
        refresh(used);
        clock.plusSeconds(60);

        assertAllRevokedBy(first);
    }

    @ParameterizedTest(name = "{0}초 뒤")
    @ValueSource(longs = {0, 1, 3600})
    @DisplayName("이어 간 뒤 버린 토큰이 들어오면 유예 없이 전체를 끊는다")
    void discardedTokenRevokesAll(final long seconds) {
        String first = refreshTokenService.issue(userId);
        String discarded = refresh(first);
        clock.plusSeconds(60);
        String resumed = refresh(first);
        refreshTokenService.issue(userId);
        clock.plusSeconds(seconds);

        assertAllRevokedBy(discarded);

        assertRejected(resumed, AuthErrorCode.SESSION_INVALID);
        assertThatThrownBy(() -> authService.refresh(first)).isInstanceOf(ZemnnniException.class);
        assertThat(live()).isEmpty();
    }

    @Test
    @DisplayName("이어 간 토큰이 여러 번 갱신된 뒤에도 버린 토큰이 들어오면 전체를 끊는다")
    void discardedTokenRevokesAllAfterFurtherRefreshes() {
        String first = refreshTokenService.issue(userId);
        String discarded = refresh(first);
        clock.plusSeconds(60);
        String current = refresh(first);
        for (int i = 0; i < 5; i++) {
            clock.plusSeconds(3000);
            current = refresh(current);
        }

        assertAllRevokedBy(discarded);
        assertRejected(current, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("두 쪽이 번갈아 갱신하면 다음 차례에 전체가 끊긴다")
    void alternatingRefreshesEnd() {
        String shared = refreshTokenService.issue(userId);
        String one = refresh(shared);
        clock.plusSeconds(60);
        String other = refresh(shared);
        clock.plusSeconds(60);

        assertAllRevokedBy(one);
        assertRejected(other, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("두 쪽이 같은 옛 토큰만 번갈아 써도 처음 바뀐 지 10분이 지나면 전체가 끊긴다")
    void repeatedResumesDoNotExtendWindow() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        for (int i = 0; i < 9; i++) {
            clock.plusSeconds(60);
            refresh(first);
            assertThat(live()).hasSize(1);
        }
        clock.plusSeconds(60);

        assertAllRevokedBy(first);
    }

    @Test
    @DisplayName("이어 가기를 되풀이해도 만료와 절대 만료가 늘지 않는다")
    void resumesInheritExpiry() {
        String first = refreshTokenService.issue(userId);
        clock.plusSeconds(Duration.ofDays(20).toSeconds());
        refresh(first);
        RefreshToken lost = live().get(0);
        LocalDateTime expiresDt = lost.getExpiresDt();
        LocalDateTime absoluteExpiresDt = lost.getAbsoluteExpiresDt();

        for (int i = 0; i < 5; i++) {
            clock.plusSeconds(60);
            refresh(first);
            refresh(first);
            assertThat(live()).hasSize(2).allSatisfy(token -> {
                assertThat(token.getExpiresDt()).isEqualTo(expiresDt);
                assertThat(token.getAbsoluteExpiresDt()).isEqualTo(absoluteExpiresDt);
            });
        }
    }

    @Test
    @DisplayName("이어 간 직후 30초 안에 같은 옛 토큰이 또 오면 하나 더 주고 앞서 준 것을 버리지 않는다")
    void graceAfterResume() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(590);
        String one = refresh(first);
        clock.plusSeconds(29);
        String two = refresh(first);

        assertThat(live()).hasSize(2);
        assertThat(refresh(one)).isNotBlank();
        assertThat(refresh(two)).isNotBlank();

        clock.plusSeconds(1);
        assertAllRevokedBy(first);
    }

    @Test
    @DisplayName("돌아올 때 네 앱이 동시에 갱신해도 모두 새 토큰을 받고 로그인이 유지된다")
    void appsReturningTogetherStayLoggedIn() throws Exception {
        ExecutorService apps = Executors.newFixedThreadPool(APPS);
        try {
            for (int round = 0; round < ROUNDS; round++) {
                String first = refreshTokenService.issue(userId);
                refresh(first);
                clock.plusSeconds(60);
                CyclicBarrier barrier = new CyclicBarrier(APPS);
                List<Future<String>> answers = new ArrayList<>();
                for (int i = 0; i < APPS; i++) {
                    answers.add(apps.submit(() -> {
                        barrier.await(10, TimeUnit.SECONDS);
                        return refresh(first);
                    }));
                }
                List<String> received = new ArrayList<>();
                for (Future<String> answer : answers) {
                    received.add(answer.get(30, TimeUnit.SECONDS));
                }

                assertThat(live()).as("round %d", round).hasSize(APPS);
                assertThat(received).doesNotHaveDuplicates().allSatisfy(raw -> assertThat(refresh(raw)).isNotBlank());
                refreshTokenService.revokeAllForUser(userId);
            }
        } finally {
            apps.shutdownNow();
        }
    }

    @ParameterizedTest(name = "갱신 {0}초 뒤 전체 끊기")
    @ValueSource(longs = {0, 60})
    @DisplayName("로그아웃처럼 전체를 끊은 뒤의 옛 토큰은 거절한다")
    void doesNotResumeAfterRevokeAll(final long seconds) {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(seconds);
        refreshTokenService.revokeAllForUser(userId);

        assertThatThrownBy(() -> authService.refresh(first)).isInstanceOf(ZemnnniException.class);
        clock.plusSeconds(60);
        assertThatThrownBy(() -> authService.refresh(first)).isInstanceOf(ZemnnniException.class);

        assertThat(live()).isEmpty();
    }

    @Test
    @DisplayName("이어 간 직후 전체를 끊으면 옛 토큰의 유예도 끝나고, 그 뒤의 로그인은 그대로다")
    void revokeAllEndsGraceAfterResume() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(60);
        refresh(first);
        refreshTokenService.revokeAllForUser(userId);
        refreshTokenService.issue(userId);

        assertRejected(first, AuthErrorCode.SESSION_INVALID);

        assertThat(live()).hasSize(1);
    }

    @Test
    @DisplayName("탈퇴로 토큰이 지워진 뒤의 옛 토큰은 거절한다")
    void doesNotResumeAfterWithdrawal() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        clock.plusSeconds(60);
        new TransactionTemplate(transactionManager)
                .executeWithoutResult(tx -> refreshTokenRepository.deleteAllByUserId(userId));

        assertRejected(first, AuthErrorCode.SESSION_INVALID);
    }

    @Test
    @DisplayName("이어 갈 수 있는 옛 쿠키로 로그아웃하면 그 사용자의 토큰이 모두 끊긴다")
    void logoutByResumableCookie() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        refreshTokenService.issue(userId);
        clock.plusSeconds(60);

        authService.logout(null, first);

        assertThat(live()).isEmpty();
        verify(logoutTimeRecorder).record(userId);
    }

    @Test
    @DisplayName("버린 쿠키로 로그아웃해도 그 사용자의 토큰이 모두 끊긴다")
    void logoutByDiscardedCookie() {
        String first = refreshTokenService.issue(userId);
        String discarded = refresh(first);
        clock.plusSeconds(60);
        refresh(first);

        authService.logout(null, discarded);

        assertThat(live()).isEmpty();
        verify(logoutTimeRecorder).record(userId);
    }

    @Test
    @DisplayName("이어 갈 수 없는 옛 쿠키로 한 로그아웃은 아무것도 바꾸지 않는다")
    void logoutByUnresumableCookieChangesNothing() {
        String first = refreshTokenService.issue(userId);
        refresh(refresh(first));
        clock.plusSeconds(60);

        authService.logout(null, first);

        assertThat(live()).hasSize(1);
        verify(logoutTimeRecorder, never()).record(anyString());
    }

    @Test
    @DisplayName("마이그레이션 전에 바뀐 토큰은 이어 가지 않고 전체를 끊는다")
    void doesNotResumeTokenRotatedBeforeMigration() {
        String first = refreshTokenService.issue(userId);
        refresh(first);
        RefreshToken child = live().get(0);
        child.setParentId(null);
        refreshTokenRepository.save(child);
        /* 옮겨 가는 동안 유예 안에 한 번 더 처리돼 부모가 적힌 토큰이 섞여도 같다 */
        refresh(first);
        clock.plusSeconds(60);

        assertAllRevokedBy(first);
    }

    @Test
    @DisplayName("이어 간 것과 버린 토큰이 들어온 것은 userId만 담아 한 줄씩 남긴다")
    void logsOnlyUserId(final CapturedOutput output) {
        String first = refreshTokenService.issue(userId);
        String discarded = refresh(first);
        clock.plusSeconds(60);
        String resumed = refresh(first);
        assertRejected(discarded, AuthErrorCode.REFRESH_TOKEN_REUSED);

        assertThat(output.getAll())
                .containsOnlyOnce("답을 받지 못한 갱신을 이어 감. userId: " + userId)
                .containsOnlyOnce("이어 가면서 버린 토큰이 들어옴. userId: " + userId)
                .doesNotContain(first, discarded, resumed);
    }
}
