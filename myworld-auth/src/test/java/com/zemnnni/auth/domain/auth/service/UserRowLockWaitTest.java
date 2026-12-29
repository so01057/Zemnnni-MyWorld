package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.controller.AuthController;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.GlobalExceptionHandler;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import jakarta.servlet.http.Cookie;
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
import org.mockito.Mockito;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.http.HttpHeaders;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.ResultActions;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

import java.time.Clock;
import java.time.Duration;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : UserRowLockWaitTest
 * @작성일 : 2026-12-25
 * @설명 : 사용자 행 잠금을 제한 시간 안에 얻지 못한 갱신·로그아웃의 응답(T-82a). 메모리 DB(H2)에 실제 저장소와 서비스를 올리고
 *        컨트롤러와 공통 예외 핸들러를 거친 응답을 본다. 이 테스트의 대기 제한은 H2의 LOCK_TIMEOUT이다.
 *        H2는 잠금 시간 초과를 낸 커넥션을 풀(Hikari)이 닫게 하므로 풀 없이 돈다. PostgreSQL에서 보내는 문장은 UserRowLockTest가 본다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t82lock;DB_CLOSE_DELAY=-1;LOCK_TIMEOUT=500",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password=",
        "spring.datasource.type=org.springframework.jdbc.datasource.SimpleDriverDataSource"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, LogoutTimeRecorder.class, UserRowLock.class, UserRowLockWaitTest.TestBeans.class})
class UserRowLockWaitTest {

    private static final String BUSY_CODE = "AUTH048";

    @TestConfiguration
    static class TestBeans {
        @Bean
        Clock clock() {
            return Clock.systemUTC();
        }
    }

    @Autowired private AuthService authService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private RefreshTokenRepository refreshTokenRepository;
    @Autowired private UserRepository userRepository;
    @Autowired private PlatformTransactionManager transactionManager;

    @MockBean private SystemSettingService settingService;
    @MockBean private PasswordEncoder passwordEncoder;
    @MockBean private StringRedisTemplate stringRedisTemplate;
    @MockBean private UserRoleResolver userRoleResolver;

    private final ExecutorService pool = Executors.newSingleThreadExecutor();
    private final CountDownLatch release = new CountDownLatch(1);
    private MockMvc mockMvc;
    private String userId;
    private ValueOperations<String, String> valueOperations;

    @BeforeEach
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        given(userRoleResolver.resolvePrimaryRole(anyString())).willReturn("USER");
        valueOperations = Mockito.mock(ValueOperations.class);
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        userId = userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .nickname("t82")
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .build()).getId();
        mockMvc = MockMvcBuilders
                .standaloneSetup(new AuthController(authService, new AuthCookieWriter(refreshTokenService)))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
    }

    @AfterEach
    void tearDown() {
        release.countDown();
        pool.shutdownNow();
    }

    /* 다른 트랜잭션이 사용자 행 잠금을 쥔 채로 둔다. 쥔 것을 확인한 뒤 돌아온다 */
    private Future<?> holdUserRow() throws Exception {
        CountDownLatch held = new CountDownLatch(1);
        Future<?> holder = pool.submit(() -> new TransactionTemplate(transactionManager).executeWithoutResult(status -> {
            refreshTokenRepository.lockUser(userId);
            held.countDown();
            try {
                release.await(30, TimeUnit.SECONDS);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        }));
        assertThat(held.await(10, TimeUnit.SECONDS)).isTrue();
        return holder;
    }

    private ResultActions silent(final String rawToken) throws Exception {
        return mockMvc.perform(post("/api/v1/auth/silent").cookie(new Cookie(AuthCookieWriter.REFRESH_COOKIE_NAME, rawToken)));
    }

    private ResultActions logout() throws Exception {
        return mockMvc.perform(post("/api/v1/auth/logout").header(AuthConstants.HEADER_USER_ID, userId));
    }

    @Test
    @DisplayName("로그아웃이 다시 시도하는 사이에 잠금이 풀리면 로그아웃이 끝난다: 토큰이 끊기고 로그아웃 시각이 적히고 쿠키가 지워진다")
    void logoutFinishesOnceUserRowIsFree() throws Exception {
        refreshTokenService.issue(userId);
        Future<?> holder = holdUserRow();
        ScheduledExecutorService timer = Executors.newSingleThreadScheduledExecutor();
        try {
            timer.schedule(release::countDown, 700, TimeUnit.MILLISECONDS);

            logout().andExpect(status().isOk())
                    .andExpect(header().exists(HttpHeaders.SET_COOKIE));
        } finally {
            timer.shutdownNow();
        }
        holder.get(10, TimeUnit.SECONDS);

        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).isEmpty();
        verify(valueOperations).set(eq(AuthConstants.logoutKey(userId)), anyString(), any(Duration.class));
    }

    @Test
    @DisplayName("로그아웃 시각을 적지 못한 로그아웃은 토큰도 끊지 않고 쿠키도 그대로 둔다")
    void logoutKeepsTokensWhenLogoutTimeIsNotRecorded() throws Exception {
        String rawToken = refreshTokenService.issue(userId);
        doThrow(new IllegalStateException("made-up"))
                .when(valueOperations).set(anyString(), anyString(), any(Duration.class));

        logout().andExpect(status().is5xxServerError())
                .andExpect(header().doesNotExist(HttpHeaders.SET_COOKIE));

        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).hasSize(1);
        silent(rawToken).andExpect(status().isOk());
    }

    @Test
    @DisplayName("로그아웃 시각을 적는 일이 제한 시간 안에 끝나지 않은 로그아웃은 5xx로 끝나고 토큰도 쿠키도 그대로 둔다")
    void logoutKeepsTokensWhenLogoutTimeWriteDoesNotFinish() throws Exception {
        String rawToken = refreshTokenService.issue(userId);
        CountDownLatch interrupted = new CountDownLatch(1);
        Mockito.doAnswer(invocation -> {
            try {
                release.await(30, TimeUnit.SECONDS);
            } catch (InterruptedException e) {
                interrupted.countDown();
            }
            return null;
        }).when(valueOperations).set(anyString(), anyString(), any(Duration.class));

        long startedAt = System.nanoTime();
        logout().andExpect(status().is5xxServerError())
                .andExpect(header().doesNotExist(HttpHeaders.SET_COOKIE));
        long elapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - startedAt);

        assertThat(elapsedMs).isBetween(LogoutTimeRecorder.WRITE_LIMIT_MS - 200, LogoutTimeRecorder.WRITE_LIMIT_MS + 3000);
        assertThat(interrupted.await(5, TimeUnit.SECONDS)).isTrue();
        verify(valueOperations).set(eq(AuthConstants.logoutKey(userId)), anyString(), any(Duration.class));
        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).hasSize(1);
        new TransactionTemplate(transactionManager).executeWithoutResult(status -> refreshTokenRepository.lockUser(userId));
        silent(rawToken).andExpect(status().isOk());
    }

    @Test
    @DisplayName("다 끝내지 못한 로그아웃은 503이고 쿠키를 지우지 않는다. 다시 보내면 마저 끝난다")
    void logoutFinishesTheRestWhenSentAgain() throws Exception {
        String otherUserId = userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .nickname("t94-other")
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .build()).getId();
        refreshTokenService.issue(userId);
        Cookie cookie = new Cookie(AuthCookieWriter.REFRESH_COOKIE_NAME, refreshTokenService.issue(otherUserId));
        Future<?> holder = holdUserRow();

        assertBusy(mockMvc.perform(post("/api/v1/auth/logout").header(AuthConstants.HEADER_USER_ID, userId).cookie(cookie)));

        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(otherUserId, YnUtils.N)).isEmpty();
        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).hasSize(1);
        verify(valueOperations, never()).set(eq(AuthConstants.logoutKey(userId)), anyString(), any(Duration.class));

        release.countDown();
        holder.get(10, TimeUnit.SECONDS);
        mockMvc.perform(post("/api/v1/auth/logout").header(AuthConstants.HEADER_USER_ID, userId).cookie(cookie))
                .andExpect(status().isOk())
                .andExpect(header().exists(HttpHeaders.SET_COOKIE));

        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).isEmpty();
        verify(valueOperations).set(eq(AuthConstants.logoutKey(userId)), anyString(), any(Duration.class));
        verify(valueOperations).set(eq(AuthConstants.logoutKey(otherUserId)), anyString(), any(Duration.class));
    }

    private void assertBusy(final ResultActions result) throws Exception {
        result.andExpect(status().isServiceUnavailable())
                .andExpect(header().string(HttpHeaders.RETRY_AFTER, String.valueOf(UserRowLockTimeoutException.RETRY_AFTER_SECONDS)))
                .andExpect(header().doesNotExist(HttpHeaders.SET_COOKIE))
                .andExpect(jsonPath("$.code").value(BUSY_CODE));
    }

    @Test
    @DisplayName("silent의 503이 싣는 Retry-After는 20초 이하다")
    void silentRetryAfterIsAtMost20Seconds() throws Exception {
        String rawToken = refreshTokenService.issue(userId);
        holdUserRow();

        String retryAfter = silent(rawToken).andExpect(status().isServiceUnavailable())
                .andReturn().getResponse().getHeader(HttpHeaders.RETRY_AFTER);

        assertThat(Long.parseLong(retryAfter)).isBetween(1L, 20L);
    }

    @Test
    @DisplayName("사용자 행 잠금을 제한 시간 안에 얻지 못한 갱신과 로그아웃은 503과 Retry-After로 답하고 토큰은 그대로다. 로그아웃 시각도 적지 않는다")
    void busyUserRowAnswers503() throws Exception {
        String rawToken = refreshTokenService.issue(userId);
        Future<?> holder = holdUserRow();

        assertBusy(silent(rawToken));
        assertBusy(logout());

        assertThat(refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N)).hasSize(1);
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
        verify(valueOperations, never()).set(anyString(), anyString(), any(Duration.class));

        release.countDown();
        holder.get(10, TimeUnit.SECONDS);

        silent(rawToken)
                .andExpect(status().isOk())
                .andExpect(header().exists(HttpHeaders.SET_COOKIE))
                .andExpect(jsonPath("$.data.accessToken").isNotEmpty());
    }
}
