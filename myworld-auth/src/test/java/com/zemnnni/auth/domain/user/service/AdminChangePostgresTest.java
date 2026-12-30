package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.service.AuthService;
import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.dto.WithdrawalRequest;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.support.PostgresTestDatabase;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import io.jsonwebtoken.Claims;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.EnumSource;
import org.junit.jupiter.params.provider.MethodSource;
import org.mockito.ArgumentCaptor;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

import java.sql.SQLException;
import java.time.Clock;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.stream.Stream;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : AdminChangePostgresTest
 * @작성일 : 2026-12-28
 * @설명 : 관리자 계정을 바꾸는 규칙과 바뀐 역할·사용 여부의 바로 적용을 실제 PostgreSQL에서 본다(T-142). 값은 모두 지어낸 것이다.
 *        ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
@DataJpaTest(properties = "spring.jpa.properties.hibernate.show_sql=false")
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, UserService.class, UserRoleResolver.class, UserRowLock.class, LastAdminGuard.class,
        UserWithdrawalService.class, AuthService.class, LoginAttemptLimiter.class, RefreshTokenService.class,
        LogoutTimeRecorder.class, AdminChangePostgresTest.ClockBean.class})
class AdminChangePostgresTest {

    private static final PostgresTestDatabase DATABASE = new PostgresTestDatabase();
    private static final String REQUESTER_ID = "made-up-requester";
    private static final int ROUNDS = 5;

    @TestConfiguration
    static class ClockBean {
        @Bean
        Clock clock() {
            return Clock.systemDefaultZone();
        }
    }

    @DynamicPropertySource
    static void database(final DynamicPropertyRegistry registry) throws SQLException {
        DATABASE.create(registry);
    }

    @AfterAll
    static void dropDatabase() throws SQLException {
        DATABASE.drop();
    }

    /* 남은 관리자를 한 명 줄이는 일 */
    enum Removal { DEMOTE, DISABLE, WITHDRAW, WITHDRAW_SELF }

    @Autowired private UserService userService;
    @Autowired private UserWithdrawalService userWithdrawalService;
    @Autowired private AuthService authService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private UserRowLock userRowLock;
    @Autowired private UserRepository userRepository;
    @Autowired private UserRoleRepository userRoleRepository;
    @Autowired private RoleRepository roleRepository;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private PlatformTransactionManager transactionManager;
    @Autowired private JdbcTemplate jdbcTemplate;

    @MockBean private SystemSettingService settingService;
    @MockBean private PasswordEncoder passwordEncoder;
    @MockBean private StringRedisTemplate stringRedisTemplate;
    @MockBean private ApiKeyService apiKeyService;

    private ValueOperations<String, String> valueOperations;

    @BeforeEach
    @SuppressWarnings("unchecked")
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(passwordEncoder.matches(any(), anyString())).willReturn(true);
        valueOperations = mock(ValueOperations.class);
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        refreshTokenRepository.deleteAllInBatch();
        userRoleRepository.deleteAllInBatch();
        userRepository.deleteAllInBatch();
    }

    private String newUser(final String role, final String useYn, final String status) {
        String id = UlidUtils.generate().toLowerCase();
        userRepository.save(User.builder().id(id).loginId("t142-" + id).password("made-up-hash").nickname("t142")
                .status(status).useYn(useYn).build());
        String roleId = roleRepository.findByRoleName("ROLE_" + role).orElseThrow().getId();
        userRoleRepository.save(UserRole.builder().id(UlidUtils.generate()).userId(id).roleId(roleId).build());
        return id;
    }

    private String newAdmin() {
        return newUser("ADMIN", YnUtils.Y, "ACTIVE");
    }

    private void run(final Removal removal, final String id) {
        run(removal, id, REQUESTER_ID);
    }

    private void run(final Removal removal, final String id, final String requesterId) {
        switch (removal) {
            case DEMOTE -> userService.changeRole(id, "USER", requesterId);
            case DISABLE -> userService.toggleStatus(id, requesterId);
            case WITHDRAW -> userWithdrawalService.withdrawByAdmin(id, requesterId);
            case WITHDRAW_SELF -> userWithdrawalService.withdrawSelf(id, new WithdrawalRequest("made-up", "탈퇴"));
        }
    }

    private boolean isRemainingAdmin(final String id) {
        User user = userRepository.findById(id).orElseThrow();
        return YnUtils.Y.equals(user.getUseYn()) && "ACTIVE".equals(user.getStatus())
                && "ADMIN".equals(userService.findUserById(id).getRole());
    }

    private void assertUnchangedAdmin(final String id) {
        assertThat(isRemainingAdmin(id)).isTrue();
        assertThat(userRepository.findById(id).orElseThrow().getLoginId()).isEqualTo("t142-" + id);
        assertThat(userRoleRepository.findAllByUserId(id)).hasSize(1);
        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(id, YnUtils.N)).hasSize(1);
        assertNotMarked(id);
    }

    private void assertNotMarked(final String id) {
        verify(valueOperations, never()).set(eq(AuthConstants.logoutKey(id)), anyString(), any(Duration.class));
    }

    private long markedAt(final String id) {
        ArgumentCaptor<String> marked = ArgumentCaptor.forClass(String.class);
        verify(valueOperations).set(eq(AuthConstants.logoutKey(id)), marked.capture(), any(Duration.class));
        return Long.parseLong(marked.getValue());
    }

    private static void assertRejected(final Runnable change, final AuthErrorCode expected) {
        assertThatThrownBy(change::run).isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    @ParameterizedTest
    @EnumSource(Removal.class)
    @DisplayName("마지막 관리자는 바꿀 수 없다. 꺼진 관리자와 탈퇴한 관리자는 남은 수에 들지 않는다")
    void lastAdminCannotBeChanged(final Removal removal) {
        String last = newAdmin();
        newUser("ADMIN", YnUtils.N, "ACTIVE");
        newUser("ADMIN", YnUtils.Y, UserWithdrawalService.STATUS_DELETED);
        newUser("USER", YnUtils.Y, "ACTIVE");
        refreshTokenService.issue(last);

        assertRejected(() -> run(removal, last), AuthErrorCode.LAST_ADMIN_REQUIRED);

        assertUnchangedAdmin(last);
    }

    @ParameterizedTest
    @EnumSource(Removal.class)
    @DisplayName("다른 관리자가 남아 있으면 바꿀 수 있다")
    void adminCanBeChangedWhileAnotherRemains(final Removal removal) {
        String admin = newAdmin();
        String other = newAdmin();

        run(removal, admin);

        assertThat(isRemainingAdmin(admin)).isFalse();
        assertThat(isRemainingAdmin(other)).isTrue();
    }

    @ParameterizedTest
    @EnumSource(value = Removal.class, names = {"DEMOTE", "DISABLE", "WITHDRAW"})
    @DisplayName("관리자 API로 자기 계정은 바꿀 수 없다")
    void ownAccountCannotBeChanged(final Removal removal) {
        String admin = newAdmin();
        newAdmin();
        refreshTokenService.issue(admin);

        assertRejected(() -> run(removal, admin, admin), AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);

        assertUnchangedAdmin(admin);
    }

    @Test
    @DisplayName("자기가 이미 가진 ADMIN을 다시 고르는 것은 마지막 관리자여도 된다")
    void ownRoleCanBeChosenAgain() {
        String admin = newAdmin();
        refreshTokenService.issue(admin);

        assertThat(userService.changeRole(admin, "ADMIN", admin).getRole()).isEqualTo("ADMIN");

        assertUnchangedAdmin(admin);
    }

    @Test
    @DisplayName("꺼진 관리자는 남은 관리자가 한 명이어도 낮추고 탈퇴시킬 수 있다")
    void disabledAdminCanBeChanged() {
        String last = newAdmin();
        String demoted = newUser("ADMIN", YnUtils.N, "ACTIVE");
        String withdrawn = newUser("ADMIN", YnUtils.N, "ACTIVE");

        run(Removal.DEMOTE, demoted);
        run(Removal.WITHDRAW, withdrawn);

        assertThat(userService.findUserById(demoted).getRole()).isEqualTo("USER");
        assertThat(userRepository.findById(withdrawn).orElseThrow().getStatus()).isEqualTo(UserWithdrawalService.STATUS_DELETED);
        assertThat(isRemainingAdmin(last)).isTrue();
    }

    @ParameterizedTest
    @EnumSource(value = Removal.class, names = {"DEMOTE", "WITHDRAW"})
    @DisplayName("켜진 관리자가 없어도 이미 꺼진 관리자는 바꿀 수 있다")
    void disabledAdminCanBeChangedWithoutEnabledAdmin(final Removal removal) {
        String disabled = newUser("ADMIN", YnUtils.N, "ACTIVE");

        run(removal, disabled);

        assertThat(userRoleRepository.findAllByUserId(disabled))
                .noneMatch(row -> row.getRoleId().equals(roleRepository.findByRoleName("ROLE_ADMIN").orElseThrow().getId()));
    }

    static Stream<Arguments> removalPairs() {
        return Arrays.stream(Removal.values())
                .flatMap(first -> Arrays.stream(Removal.values()).map(second -> Arguments.of(first, second)));
    }

    private boolean someoneWaitsForLock() {
        Integer waiting = jdbcTemplate.queryForObject("SELECT count(*) FROM pg_stat_activity"
                + " WHERE datname = current_database() AND wait_event_type = 'Lock'", Integer.class);
        return waiting != null && waiting > 0;
    }

    /* 첫째 일을 끝내고 커밋하기 전에 둘째 일을 시작하고, 둘째가 잠금을 기다리는 것을 본 뒤에 커밋한다 */
    @ParameterizedTest(name = "{0} 다음 {1}")
    @MethodSource("removalPairs")
    @DisplayName("관리자 둘을 바꿔도 마지막 관리자는 남는다")
    void overlappingChangesLeaveOneAdmin(final Removal first, final Removal second) {
        String one = newAdmin();
        String other = newAdmin();
        refreshTokenService.issue(other);

        CompletableFuture<Void> running = new TransactionTemplate(transactionManager).execute(tx -> {
            run(first, one);
            userRepository.flush();
            CompletableFuture<Void> started = CompletableFuture.runAsync(() -> run(second, other));
            long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(4);
            boolean waited = false;
            while (!waited && !started.isDone() && System.nanoTime() < deadline) {
                waited = someoneWaitsForLock();
                pause();
            }
            assertThat(waited).as("둘째 일이 첫째의 커밋을 기다림").isTrue();
            return started;
        });

        assertThatThrownBy(() -> running.get(30, TimeUnit.SECONDS)).isInstanceOf(ExecutionException.class)
                .cause().isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.LAST_ADMIN_REQUIRED);
        assertThat(isRemainingAdmin(one)).isFalse();
        assertUnchangedAdmin(other);
    }

    private static void pause() {
        try {
            Thread.sleep(20);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    @Test
    @DisplayName("관리자를 모두 바꿔도 마지막 관리자는 남는다")
    void allAtOnceLeavesOneAdmin() throws Exception {
        Removal[] removals = Removal.values();
        ExecutorService pool = Executors.newFixedThreadPool(removals.length);
        try {
            for (int round = 0; round < ROUNDS; round++) {
                List<String> admins = new ArrayList<>();
                List<Future<AuthErrorCode>> running = new ArrayList<>();
                CyclicBarrier barrier = new CyclicBarrier(removals.length);
                for (Removal removal : removals) {
                    String admin = newAdmin();
                    admins.add(admin);
                    running.add(pool.submit(() -> {
                        barrier.await(10, TimeUnit.SECONDS);
                        try {
                            run(removal, admin);
                            return null;
                        } catch (ZemnnniException e) {
                            return (AuthErrorCode) e.getErrorCode();
                        }
                    }));
                }
                List<AuthErrorCode> answers = new ArrayList<>();
                for (Future<AuthErrorCode> work : running) {
                    answers.add(work.get(30, TimeUnit.SECONDS));
                }

                assertThat(answers).filteredOn(answer -> answer != null).containsExactly(AuthErrorCode.LAST_ADMIN_REQUIRED);
                assertThat(admins).filteredOn(this::isRemainingAdmin).hasSize(1);
                userRoleRepository.deleteAllInBatch();
                userRepository.deleteAllInBatch();
            }
        } finally {
            pool.shutdownNow();
        }
    }

    @Test
    @DisplayName("역할을 낮추거나 계정을 끌 때만 로그아웃 시각을 적는다")
    void marksOnlyWhenAccessShrinks() {
        newAdmin();
        String user = newUser("USER", YnUtils.Y, "ACTIVE");
        String disabledUser = newUser("USER", YnUtils.N, "ACTIVE");
        userService.changeRole(user, "USER", REQUESTER_ID);
        userService.changeRole(user, "ADMIN", REQUESTER_ID);
        userService.changeRole(user, "ADMIN", REQUESTER_ID);
        userService.toggleStatus(disabledUser, REQUESTER_ID);
        assertNotMarked(user);
        assertNotMarked(disabledUser);

        userService.changeRole(user, "USER", REQUESTER_ID);
        userService.toggleStatus(disabledUser, REQUESTER_ID);

        assertThat(markedAt(user)).isPositive();
        assertThat(markedAt(disabledUser)).isPositive();
    }

    @ParameterizedTest
    @EnumSource(value = Removal.class, names = {"DEMOTE", "DISABLE"})
    @DisplayName("로그아웃 시각을 적지 못하면 역할과 사용 여부는 그대로다")
    void changeIsUndoneWhenMarkFails(final Removal removal) {
        String admin = newAdmin();
        newAdmin();
        willThrow(new IllegalStateException("made-up")).given(valueOperations).set(anyString(), anyString(), any(Duration.class));

        assertThatThrownBy(() -> run(removal, admin)).isInstanceOf(IllegalStateException.class);

        assertThat(isRemainingAdmin(admin)).isTrue();
        assertThat(userRoleRepository.findAllByUserId(admin)).hasSize(1);
    }

    @Test
    @DisplayName("역할을 낮춘 바로 뒤에 갱신하면 로그아웃 시각보다 뒤에 발급된 새 역할의 토큰을 받는다")
    void refreshAfterDemotionGivesNewRole() {
        newAdmin();
        for (int round = 0; round < ROUNDS; round++) {
            String admin = newAdmin();
            String refreshToken = refreshTokenService.issue(admin);
            Claims before = JwtUtils.parseAndValidateToken(JwtUtils.generateToken(admin, "ADMIN"));

            userService.changeRole(admin, "USER", REQUESTER_ID);
            Claims after = JwtUtils.parseAndValidateToken(authService.refresh(refreshToken).response().getAccessToken());

            long markedAt = markedAt(admin);
            assertThat(before.getIssuedAt().getTime()).isLessThanOrEqualTo(markedAt);
            assertThat(after.getIssuedAt().getTime()).isGreaterThan(markedAt);
            assertThat(after.get("role", String.class)).isEqualTo("USER");
        }
    }

    @Test
    @DisplayName("관리자가 아닌 사용자의 탈퇴는 관리자가 없어도 끝난다")
    void ordinaryUserCanWithdraw() {
        String byAdmin = newUser("USER", YnUtils.Y, "ACTIVE");
        String bySelf = newUser("USER", YnUtils.Y, "ACTIVE");

        run(Removal.WITHDRAW, byAdmin);
        run(Removal.WITHDRAW_SELF, bySelf);

        assertThat(List.of(byAdmin, bySelf)).allSatisfy(id -> {
            assertThat(userRepository.findById(id).orElseThrow().getStatus()).isEqualTo(UserWithdrawalService.STATUS_DELETED);
            assertThat(markedAt(id)).isPositive();
        });
    }

    @Test
    @DisplayName("같은 사용자 행을 여럿이 기다려도 저마다 제한 시간 안에 AUTH048로 끝난다")
    void queuedRequestsKeepWaitLimit() throws Exception {
        String id = newUser("USER", YnUtils.Y, "ACTIVE");
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        ExecutorService pool = Executors.newFixedThreadPool(4);
        try {
            Future<?> holder = pool.submit(() -> new TransactionTemplate(transactionManager).executeWithoutResult(tx -> {
                userRowLock.lockUser(id);
                held.countDown();
                try {
                    release.await(30, TimeUnit.SECONDS);
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
            }));
            assertThat(held.await(10, TimeUnit.SECONDS)).isTrue();
            List<Future<Long>> waits = new ArrayList<>();
            for (int i = 0; i < 3; i++) {
                waits.add(pool.submit(() -> waitedMsUntilBusy(id)));
                Thread.sleep(700);
            }

            for (Future<Long> wait : waits) {
                assertThat(wait.get(30, TimeUnit.SECONDS))
                        .isBetween(UserRowLock.WAIT_LIMIT_MS - 500, UserRowLock.WAIT_LIMIT_MS + 1500);
            }
            release.countDown();
            holder.get(10, TimeUnit.SECONDS);
        } finally {
            release.countDown();
            pool.shutdownNow();
        }
    }

    private long waitedMsUntilBusy(final String id) {
        long startedAt = System.nanoTime();
        assertThatThrownBy(() -> userWithdrawalService.withdraw(id)).isInstanceOf(UserRowLockTimeoutException.class);
        return TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt);
    }
}
