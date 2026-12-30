package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.dto.LoginRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.service.AuthService;
import com.zemnnni.auth.domain.auth.service.OAuthPendingService;
import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.entity.TossVerification;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.auth.toss.service.TossVerificationService;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.dto.UserPreferenceUpdateRequest;
import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserOauth;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.support.PostgresTestDatabase;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.storage.StorageClient;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.EnumSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.http.HttpMethod;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.mock.web.MockMultipartFile;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;
import org.springframework.web.client.RestTemplate;

import javax.imageio.ImageIO;
import java.awt.image.BufferedImage;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.sql.SQLException;
import java.time.Clock;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.contains;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : UserChangeOverlapPostgresTest
 * @작성일 : 2026-12-27
 * @설명 : 사용자 정보를 바꾸는 일과 탈퇴를 차례로 처리하는지 실제 PostgreSQL에서 본다(T-136). 값은 모두 지어낸 것이다.
 *        ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
@DataJpaTest(properties = {
        "spring.jpa.properties.hibernate.show_sql=false",
        "auth.identity-verification.enabled=true",
        /* 겹치는 요청이 저마다 커넥션을 쥔 채 서로를 기다리므로 요청 수보다 커야 한다 */
        "spring.datasource.hikari.maximum-pool-size=16"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, UserService.class, UserRoleResolver.class, UserRowLock.class, LastAdminGuard.class, UserWithdrawalService.class,
        UserPreferenceService.class, UserAppIconService.class, AuthService.class, LoginAttemptLimiter.class,
        RefreshTokenService.class, OAuthPendingService.class, OAuthPendingStore.class, TossVerificationService.class,
        UserChangeOverlapPostgresTest.ClockBean.class})
class UserChangeOverlapPostgresTest {

    private static final PostgresTestDatabase DATABASE = new PostgresTestDatabase();
    private static final int ROUNDS = 20;
    private static final String APP_KEY = "plan";
    /* 바꾸기를 부른 관리자. 바꾸는 대상과 다르기만 하면 된다 */
    private static final String REQUESTER_ID = "made-up-requester";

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

    /* 탈퇴와 겹쳐 볼 일과, 탈퇴가 먼저 끝났을 때의 답 */
    enum Change {
        TOGGLE_STATUS(AuthErrorCode.USER_NOT_FOUND),
        CHANGE_ROLE(AuthErrorCode.USER_NOT_FOUND),
        CREATE_PREFERENCE(AuthErrorCode.USER_NOT_FOUND),
        UPLOAD_ICON(AuthErrorCode.USER_NOT_FOUND),
        REQUEST_VERIFICATION(AuthErrorCode.USER_NOT_FOUND),
        CONFIRM_VERIFICATION(AuthErrorCode.USER_NOT_FOUND),
        LOGIN(AuthErrorCode.LOGIN_FAILED),
        SOCIAL_LOGIN(AuthErrorCode.ACCOUNT_DISABLED),
        SOCIAL_LINK(AuthErrorCode.ACCOUNT_DISABLED);

        private final AuthErrorCode afterWithdrawal;

        Change(final AuthErrorCode afterWithdrawal) {
            this.afterWithdrawal = afterWithdrawal;
        }
    }

    @Autowired private UserService userService;
    @Autowired private UserWithdrawalService userWithdrawalService;
    @Autowired private UserPreferenceService userPreferenceService;
    @Autowired private UserRowLock userRowLock;
    @Autowired private UserAppIconService userAppIconService;
    @Autowired private AuthService authService;
    @Autowired private OAuthPendingService oAuthPendingService;
    @Autowired private OAuthPendingStore pendingStore;
    @Autowired private TossVerificationService tossVerificationService;
    @Autowired private UserRepository userRepository;
    @Autowired private UserRoleRepository userRoleRepository;
    @Autowired private RoleRepository roleRepository;
    @Autowired private UserOauthRepository userOauthRepository;
    @Autowired private UserPreferenceRepository userPreferenceRepository;
    @Autowired private UserAppIconRepository userAppIconRepository;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private TossVerificationRepository tossVerificationRepository;
    @Autowired private PlatformTransactionManager transactionManager;
    @Autowired private JdbcTemplate jdbcTemplate;

    @MockBean private SystemSettingService settingService;
    @MockBean private PasswordEncoder passwordEncoder;
    @MockBean private LogoutTimeRecorder logoutTimeRecorder;
    @MockBean private ApiKeyService apiKeyService;
    @MockBean private StorageClient storageClient;

    private String userId;
    private byte[] image;

    @BeforeEach
    void setUp() throws IOException {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(passwordEncoder.encode(any())).willReturn("made-up-hash");
        given(passwordEncoder.matches(any(), anyString())).willReturn(true);
        RestTemplate restTemplate = mock(RestTemplate.class);
        given(restTemplate.exchange(anyString(), any(HttpMethod.class), any(), eq(Map.class)))
                .willReturn(ResponseEntity.ok(Map.of("identityVerificationId", "made-up", "status", "DONE", "name", "t136")));
        ReflectionTestUtils.setField(tossVerificationService, "restTemplate", restTemplate);
        ByteArrayOutputStream png = new ByteArrayOutputStream();
        ImageIO.write(new BufferedImage(256, 256, BufferedImage.TYPE_INT_RGB), "png", png);
        image = png.toByteArray();
        userId = newUser();
        /* 마지막 관리자를 지키는 규칙에 걸리지 않게 관리자를 한 명 둔다 */
        userService.changeRole(newUser(), "ADMIN", REQUESTER_ID);
    }

    /* 모든 칸이 차 있고, 카카오가 이어져 있고, 본인 확인을 기다리는 사용자. 개인 설정은 없다 */
    private String newUser() {
        String id = UlidUtils.generate().toLowerCase();
        userRepository.save(User.builder().id(id).loginId("t136-" + id).password("made-up-hash").nickname("t136")
                .status("ACTIVE").useYn(YnUtils.Y).email(emailOf(id)).emailVerifiedYn(YnUtils.Y)
                .authProvider(AuthProvider.KAKAO).oauth2Id("kakao-" + id).build());
        userOauthRepository.save(UserOauth.builder().id(UlidUtils.generate()).userId(id).provider("KAKAO")
                .providerUid("kakao-" + id).email(emailOf(id)).createdAt(LocalDateTime.now()).build());
        userService.changeRole(id, "USER", REQUESTER_ID);
        tossVerificationRepository.save(TossVerification.builder().id(UlidUtils.generate()).userId(id)
                .verificationId("iv-" + id).status("REQUESTED").build());
        return id;
    }

    private static String emailOf(final String id) {
        return id + "@example.com";
    }

    private void run(final Change change, final String id) {
        switch (change) {
            case TOGGLE_STATUS -> userService.toggleStatus(id, REQUESTER_ID);
            case CHANGE_ROLE -> userService.changeRole(id, "ADMIN", REQUESTER_ID);
            case CREATE_PREFERENCE -> userPreferenceService.getUserPreference(id);
            case UPLOAD_ICON -> userAppIconService.uploadIcon(id, APP_KEY,
                    new MockMultipartFile("file", "t136.png", "image/png", image));
            case REQUEST_VERIFICATION -> tossVerificationService.requestVerification(id, "https://example.com/t136");
            case CONFIRM_VERIFICATION -> tossVerificationService.confirmVerification("iv-" + id, id);
            case LOGIN -> authService.login(new LoginRequest("t136-" + id, "made-up"));
            case SOCIAL_LOGIN -> confirm(pendingStore.save(
                    pendingStore.buildExisting(id, "KAKAO", "kakao-" + id, emailOf(id), true, "t136")));
            case SOCIAL_LINK -> confirm(pendingStore.save(
                    pendingStore.buildLink(id, "GOOGLE", "google-" + id, emailOf(id), "t136")));
        }
    }

    private void confirm(final String token) {
        oAuthPendingService.confirm(token, pendingStore.bindBrowser(token));
    }

    /* first를 끝내고 커밋하기 전에 second를 시작한다. second가 잠금을 기다리거나 끝난 뒤에 first를 커밋한다 */
    private CompletableFuture<Void> overlap(final Runnable first, final Runnable second) {
        return new TransactionTemplate(transactionManager).execute(tx -> {
            first.run();
            userRepository.flush();
            CompletableFuture<Void> running = CompletableFuture.runAsync(second);
            long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(4);
            while (!running.isDone() && !someoneWaitsForLock() && System.nanoTime() < deadline) {
                pause();
            }
            return running;
        });
    }

    private boolean someoneWaitsForLock() {
        Integer waiting = jdbcTemplate.queryForObject("SELECT count(*) FROM pg_stat_activity"
                + " WHERE datname = current_database() AND wait_event_type = 'Lock'", Integer.class);
        return waiting != null && waiting > 0;
    }

    private static void pause() {
        try {
            Thread.sleep(20);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private void assertWithdrawn(final String id) {
        User user = userRepository.findById(id).orElseThrow();
        assertThat(user.getStatus()).isEqualTo(UserWithdrawalService.STATUS_DELETED);
        assertThat(user.getUseYn()).isEqualTo(YnUtils.N);
        assertThat(user.getIdentityVerified()).isEqualTo(YnUtils.N);
        assertThat(user.getLoginId()).isNull();
        assertThat(user.getEmail()).isNull();
        assertThat(user.getOauth2Id()).isNull();
        assertThat(user.getPassword()).isNull();
        assertThat(user.getNickname()).isEqualTo(UserWithdrawalService.WITHDRAWN_NICKNAME);
        assertThat(userRoleRepository.findAllByUserId(id)).isEmpty();
        assertThat(userOauthRepository.findAllByUserId(id)).isEmpty();
        assertThat(userPreferenceRepository.findByUserId(id)).isEmpty();
        assertThat(userAppIconRepository.findByUserIdAndAppKeyAndStatus(id, APP_KEY, IconStatus.ACTIVE.value())).isEmpty();
        assertThat(refreshTokenRepository.findAll()).noneMatch(token -> token.getUserId().equals(id));
        assertThat(tossVerificationRepository.findAll()).noneMatch(row -> id.equals(row.getUserId()));
    }

    @ParameterizedTest
    @EnumSource(Change.class)
    @DisplayName("탈퇴 다음 차례의 일은 거절되고 아무것도 남기지 않는다")
    void changeAfterWithdrawal(final Change change) {
        CompletableFuture<Void> changed = overlap(() -> userWithdrawalService.withdraw(userId), () -> run(change, userId));

        assertThatThrownBy(() -> changed.get(30, TimeUnit.SECONDS)).isInstanceOf(ExecutionException.class)
                .cause().isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(change.afterWithdrawal);
        assertWithdrawn(userId);
    }

    @ParameterizedTest
    @EnumSource(Change.class)
    @DisplayName("다른 일 다음 차례의 탈퇴는 그 일이 남긴 것까지 비운다")
    void withdrawalAfterChange(final Change change) throws Exception {
        CompletableFuture<Void> withdrawn = overlap(() -> run(change, userId), () -> userWithdrawalService.withdraw(userId));

        withdrawn.get(30, TimeUnit.SECONDS);
        assertWithdrawn(userId);
    }

    @ParameterizedTest
    @EnumSource(Change.class)
    @DisplayName("겹치지 않으면 저장하고 끝난다")
    void changeAlone(final Change change) {
        run(change, userId);

        User user = userRepository.findById(userId).orElseThrow();
        assertThat(user.getUseYn()).isEqualTo(change == Change.TOGGLE_STATUS ? YnUtils.N : YnUtils.Y);
        assertThat(user.getIdentityVerified()).isEqualTo(change == Change.CONFIRM_VERIFICATION ? YnUtils.Y : YnUtils.N);
        assertThat(userService.findUserById(userId).getRole()).isEqualTo(change == Change.CHANGE_ROLE ? "ADMIN" : "USER");
        assertThat(userPreferenceRepository.findByUserId(userId).isPresent()).isEqualTo(change == Change.CREATE_PREFERENCE);
        assertThat(userAppIconRepository.findByUserIdAndAppKeyAndStatus(userId, APP_KEY, IconStatus.ACTIVE.value()).isPresent())
                .isEqualTo(change == Change.UPLOAD_ICON);
        assertThat(userOauthRepository.findAllByUserId(userId)).hasSize(change == Change.SOCIAL_LINK ? 2 : 1);
        assertThat(refreshTokenRepository.findAll()).filteredOn(token -> token.getUserId().equals(userId))
                .hasSize(change == Change.LOGIN || change == Change.SOCIAL_LOGIN || change == Change.SOCIAL_LINK ? 1 : 0);
        assertThat(tossVerificationRepository.findAll()).filteredOn(row -> userId.equals(row.getUserId()))
                .hasSize(change == Change.REQUEST_VERIFICATION ? 2 : 1);
        verify(storageClient, never()).delete(anyString());
    }

    @Test
    @DisplayName("사용 여부 바꾸기 둘은 차례로 처리되어 처음 값으로 돌아온다")
    void toggleTwice() throws Exception {
        overlap(() -> run(Change.TOGGLE_STATUS, userId), () -> run(Change.TOGGLE_STATUS, userId)).get(30, TimeUnit.SECONDS);

        assertThat(userRepository.findById(userId).orElseThrow().getUseYn()).isEqualTo(YnUtils.Y);
    }

    /* second가 비어 있지 않으면 역할 행을 둘로 만들어 놓고 바꾼다. 처음 역할은 USER다 */
    @ParameterizedTest(name = "더 가진 역할 {0} → 고른 역할 {1}")
    @CsvSource({",USER", ",ADMIN", "ADMIN,USER", "ADMIN,ADMIN"})
    @DisplayName("역할을 바꾸면 고른 역할 하나만 남고, 이미 가진 역할의 행은 그대로 둔다")
    void changeRoleLeavesChosenRole(final String second, final String chosen) {
        if (second != null) {
            userRoleRepository.save(UserRole.builder().id(UlidUtils.generate()).userId(userId).roleId(roleId(second)).build());
        }
        List<String> kept = userRoleRepository.findAllByUserId(userId).stream()
                .filter(row -> row.getRoleId().equals(roleId(chosen))).map(UserRole::getId).toList();

        assertThat(userService.changeRole(userId, chosen, REQUESTER_ID).getRole()).isEqualTo(chosen);

        List<UserRole> rows = userRoleRepository.findAllByUserId(userId);
        assertThat(rows).extracting(UserRole::getRoleId).containsExactly(roleId(chosen));
        if (!kept.isEmpty()) {
            assertThat(rows).extracting(UserRole::getId).containsExactlyElementsOf(kept);
        }
    }

    private String roleId(final String role) {
        return roleRepository.findByRoleName("ROLE_" + role).orElseThrow().getId();
    }

    @Test
    @DisplayName("저장하지 못한 아이콘은 올린 파일을 지운다")
    void rejectedIconLeavesNoFile() {
        userWithdrawalService.withdraw(userId);

        assertThatThrownBy(() -> run(Change.UPLOAD_ICON, userId)).isInstanceOf(ZemnnniException.class);

        verify(storageClient, times(3)).upload(contains(userId), any(), anyString());
        verify(storageClient, times(3)).delete(contains(userId));
    }

    @Test
    @DisplayName("개인 설정 수정과 탈퇴는 어느 쪽이 먼저여도 설정이 남지 않는다")
    void updatePreferenceAndWithdrawal() throws Exception {
        UserPreferenceUpdateRequest request = UserPreferenceUpdateRequest.builder().language("en").build();
        run(Change.CREATE_PREFERENCE, userId);
        overlap(() -> userPreferenceService.updateUserPreference(userId, request), () -> userWithdrawalService.withdraw(userId))
                .get(30, TimeUnit.SECONDS);
        assertWithdrawn(userId);

        String other = newUser();
        run(Change.CREATE_PREFERENCE, other);
        CompletableFuture<Void> updated = overlap(() -> userWithdrawalService.withdraw(other),
                () -> userPreferenceService.updateUserPreference(other, request));
        assertUserNotFound(updated);
        assertWithdrawn(other);
    }

    @Test
    @DisplayName("겹친 개인 설정 수정 둘은 차례로 처리되어 둘 다 남는다")
    void updatePreferenceTwice() throws Exception {
        run(Change.CREATE_PREFERENCE, userId);

        overlap(() -> userPreferenceService.updateUserPreference(userId,
                        UserPreferenceUpdateRequest.builder().language("en").build()),
                () -> userPreferenceService.updateUserPreference(userId,
                        UserPreferenceUpdateRequest.builder().accentColor("#112233").build()))
                .get(30, TimeUnit.SECONDS);

        assertThat(userPreferenceRepository.findByUserId(userId).orElseThrow())
                .returns("en", UserPreference::getLanguage)
                .returns("#112233", UserPreference::getAccentColor);
    }

    private static void assertUserNotFound(final CompletableFuture<Void> running) {
        assertThatThrownBy(() -> running.get(30, TimeUnit.SECONDS)).isInstanceOf(ExecutionException.class)
                .cause().isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.USER_NOT_FOUND);
    }

    /* 강조색 칸이 생기기 전에 만든 설정처럼 강조색을 비운다 */
    private void createPreferenceWithoutAccentColor(final String id) {
        run(Change.CREATE_PREFERENCE, id);
        jdbcTemplate.update("UPDATE auth_user_preferences SET accent_color = NULL WHERE user_id = ?", id);
    }

    @Test
    @DisplayName("빈 강조색을 채우는 조회와 탈퇴는 어느 쪽이 먼저여도 설정이 남지 않는다")
    void fillAccentColorAndWithdrawal() throws Exception {
        createPreferenceWithoutAccentColor(userId);
        overlap(() -> userPreferenceService.getUserPreference(userId), () -> userWithdrawalService.withdraw(userId))
                .get(30, TimeUnit.SECONDS);
        assertWithdrawn(userId);

        String other = newUser();
        createPreferenceWithoutAccentColor(other);
        CompletableFuture<Void> read = overlap(() -> userWithdrawalService.withdraw(other),
                () -> userPreferenceService.getUserPreference(other));
        assertUserNotFound(read);
        assertWithdrawn(other);
    }

    @Test
    @DisplayName("빈 강조색을 채우는 조회는 먼저 끝난 수정의 색을 덮지 않는다")
    void fillAccentColorAfterUpdate() throws Exception {
        createPreferenceWithoutAccentColor(userId);

        overlap(() -> userPreferenceService.updateUserPreference(userId,
                        UserPreferenceUpdateRequest.builder().accentColor("#112233").build()),
                () -> assertThat(userPreferenceService.getUserPreference(userId).getAccentColor()).isEqualTo("#112233"))
                .get(30, TimeUnit.SECONDS);

        assertThat(userPreferenceRepository.findByUserId(userId).orElseThrow().getAccentColor()).isEqualTo("#112233");
    }

    @Test
    @DisplayName("저장할 것이 없는 설정 조회는 잠긴 사용자 행을 기다리지 않는다")
    void readPreferenceWhileUserRowLocked() {
        run(Change.CREATE_PREFERENCE, userId);

        new TransactionTemplate(transactionManager).executeWithoutResult(tx -> {
            userRowLock.lockUser(userId);
            CompletableFuture<Void> read = CompletableFuture.runAsync(() -> run(Change.CREATE_PREFERENCE, userId));
            /* 잠금 대기 제한(5초)보다 짧게 기다린다 */
            assertThat(read).succeedsWithin(Duration.ofSeconds(3));
        });
    }

    @Test
    @DisplayName("모든 일이 한꺼번에 와도 정해진 답으로 끝나고 탈퇴한 사용자의 정보가 남지 않는다")
    void everythingAtOnce() throws Exception {
        Change[] changes = Change.values();
        ExecutorService pool = Executors.newFixedThreadPool(changes.length + 1);
        try {
            for (int round = 0; round < ROUNDS; round++) {
                String id = newUser();
                CyclicBarrier barrier = new CyclicBarrier(changes.length + 1);
                List<Future<?>> running = new ArrayList<>();
                running.add(pool.submit(() -> {
                    barrier.await(10, TimeUnit.SECONDS);
                    userWithdrawalService.withdraw(id);
                    return null;
                }));
                for (Change change : changes) {
                    running.add(pool.submit(() -> {
                        barrier.await(10, TimeUnit.SECONDS);
                        try {
                            run(change, id);
                        } catch (ZemnnniException e) {
                            /* 사용 여부를 끈 뒤 차례가 온 로그인은 AUTH002, 탈퇴로 인증 행이 지워진 뒤의 확인은 AUTH039다 */
                            assertThat(e.getErrorCode()).isIn(change.afterWithdrawal, AuthErrorCode.ACCOUNT_LOCKED,
                                    AuthErrorCode.TOSS_VERIFICATION_NOT_FOUND);
                        }
                        return null;
                    }));
                }
                for (Future<?> work : running) {
                    work.get(30, TimeUnit.SECONDS);
                }
                assertWithdrawn(id);
            }
        } finally {
            pool.shutdownNow();
        }
    }
}
