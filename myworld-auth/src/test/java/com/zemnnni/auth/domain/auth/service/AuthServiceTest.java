package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.LoginRequest;
import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.time.Duration;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

@ExtendWith(MockitoExtension.class)
class AuthServiceTest {

    @Mock
    private UserRepository userRepository;

    @Mock
    private UserRoleResolver userRoleResolver;

    @Mock
    private UserPreferenceRepository userPreferenceRepository;

    @Mock
    private PasswordEncoder passwordEncoder;

    @Mock
    private StringRedisTemplate stringRedisTemplate;

    @Mock
    private ValueOperations<String, String> valueOperations;

    @Mock
    private RefreshTokenService refreshTokenService;

    @Mock
    private UserRowLock userRowLock;

    private AuthService authService;

    @BeforeEach
    void setUp() {
        authService = authServiceWithWriteLimit(LogoutTimeRecorder.WRITE_LIMIT_MS);
    }

    private AuthService authServiceWithWriteLimit(final long writeLimitMs) {
        return new AuthService(userRepository, userPreferenceRepository, passwordEncoder,
                LogoutTimeRecorder.withWriteLimit(stringRedisTemplate, writeLimitMs), refreshTokenService, userRoleResolver,
                new LoginAttemptLimiter(), userRowLock);
    }

    @Test
    @DisplayName("올바른 로그인 정보 입력 시 로그인 성공 및 JWT·리프레시 토큰 반환")
    void login_Success() {
        /* given */
        LoginRequest request = new LoginRequest("testuser", "correct_pwd");
        
        User mockUser = User.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .password("hashed_pwd")
                .nickname("투자천재")
                .useYn("Y")
                .build();

        given(userRepository.findByLoginId("testuser")).willReturn(Optional.of(mockUser));
        given(passwordEncoder.matches("correct_pwd", "hashed_pwd")).willReturn(true);
        given(userRowLock.lockActiveUser(mockUser.getId())).willReturn(Optional.of(mockUser));
        given(userRoleResolver.resolvePrimaryRole(mockUser.getId())).willReturn("USER");
        given(userPreferenceRepository.findByUserId(mockUser.getId())).willReturn(Optional.empty());
        given(refreshTokenService.issue(mockUser.getId())).willReturn("raw-refresh-token");

        /* when */
        AuthService.AuthTokens tokens = authService.login(request);
        LoginResponse response = tokens.response();

        /* then */
        assertThat(response).isNotNull();
        assertThat(response.getAccessToken()).isNotNull();
        assertThat(tokens.refreshToken()).isEqualTo("raw-refresh-token");
        assertThat(response.getUser().getLoginId()).isEqualTo("testuser");
        assertThat(response.getUser().getRole()).isEqualTo("USER");
    }

    @Test
    @DisplayName("비밀번호 불일치 시 예외 발생 검증")
    void login_PasswordMismatch_ThrowsException() {
        /* given */
        LoginRequest request = new LoginRequest("testuser", "wrong_pwd");
        
        User mockUser = User.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .password("hashed_pwd")
                .useYn("Y")
                .build();

        given(userRepository.findByLoginId("testuser")).willReturn(Optional.of(mockUser));
        given(passwordEncoder.matches("wrong_pwd", "hashed_pwd")).willReturn(false);

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            authService.login(request);
        });
        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.LOGIN_FAILED);
    }

    @Test
    @DisplayName("값이 빈 로그인 요청은 조회 전에 거절한다")
    void login_BlankValue_RejectedBeforeLookup() {
        LoginRequest[] requests = {
                null, new LoginRequest(), new LoginRequest(null, "pwd"), new LoginRequest("", "pwd"),
                new LoginRequest("   ", "pwd"), new LoginRequest("testuser", null), new LoginRequest("testuser", ""),
                new LoginRequest("testuser", "   ")};

        for (LoginRequest request : requests) {
            ZemnnniException exception = assertThrows(ZemnnniException.class, () -> authService.login(request));
            assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.LOGIN_FAILED);
        }
        verifyNoInteractions(userRepository, passwordEncoder, refreshTokenService);
    }

    @Test
    @DisplayName("비밀번호가 없는 계정은 비밀번호 로그인을 거절한다")
    void login_AccountWithoutPassword_Rejected() {
        for (String stored : new String[] {null, ""}) {
            User mockUser = User.builder()
                    .id("01hqp15abcde1234567890efgh")
                    .loginId("testuser")
                    .password(stored)
                    .useYn("Y")
                    .build();
            given(userRepository.findByLoginId("testuser")).willReturn(Optional.of(mockUser));

            ZemnnniException exception = assertThrows(ZemnnniException.class,
                    () -> authService.login(new LoginRequest("testuser", "any_pwd")));
            assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.LOGIN_FAILED);
        }
        verifyNoInteractions(refreshTokenService);
    }

    @Test
    @DisplayName("잠금된 계정(useYn = N) 로그인 시도 시 예외 발생 검증")
    void login_LockedAccount_ThrowsException() {
        /* given */
        LoginRequest request = new LoginRequest("testuser", "correct_pwd");

        User mockUser = User.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .password("hashed_pwd")
                .useYn("N")
                .build();

        given(userRepository.findByLoginId("testuser")).willReturn(Optional.of(mockUser));
        given(passwordEncoder.matches("correct_pwd", "hashed_pwd")).willReturn(true);
        given(userRowLock.lockActiveUser(mockUser.getId())).willReturn(Optional.of(mockUser));

        /* when & then */
        ZemnnniException exception = assertThrows(ZemnnniException.class, () -> {
            authService.login(request);
        });
        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.ACCOUNT_LOCKED);

        ZemnnniException mismatch = assertThrows(ZemnnniException.class,
                () -> authService.login(new LoginRequest("testuser", "wrong_pwd")));
        assertThat(mismatch.getErrorCode()).isEqualTo(AuthErrorCode.LOGIN_FAILED);
    }

    @Test
    @DisplayName("게이트웨이가 넣어 준 사용자로 로그아웃하면 Redis에 로그아웃 시각 마커가 TTL과 함께 기록된다")
    void logout_RecordsLogoutMarkerInRedis() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";

        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        runAfterRevoked();

        /* when */
        authService.logout(userId, null);

        /* then */
        verify(valueOperations).set(eq(AuthConstants.logoutKey(userId)), anyString(), eq(Duration.ofMillis(JwtUtils.getExpirationTimeMs())));
        verify(refreshTokenService).revokeAllForUser(eq(userId), eq(AuthService.LOGOUT_LOCK_WAIT_LIMIT_MS), any(Runnable.class));
    }

    /* 리프레시 토큰을 끊은 뒤에 돌리라고 넘긴 일을 돌린다 */
    @Test
    @DisplayName("로그아웃 시각을 적는 일이 제한 시간 안에 끝나지 않으면 로그아웃은 예외로 끝나고 다시 시도하지 않는다")
    void logout_FailsWhenLogoutTimeWriteDoesNotFinish() throws Exception {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        java.util.concurrent.CountDownLatch interrupted = new java.util.concurrent.CountDownLatch(1);
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        doAnswer(invocation -> {
            try {
                new java.util.concurrent.CountDownLatch(1).await(30, java.util.concurrent.TimeUnit.SECONDS);
            } catch (InterruptedException e) {
                interrupted.countDown();
            }
            return null;
        }).when(valueOperations).set(anyString(), anyString(), any(Duration.class));
        runAfterRevoked();
        authService = authServiceWithWriteLimit(100);

        /* when & then */
        assertThrows(org.springframework.dao.QueryTimeoutException.class, () -> authService.logout(userId, null));
        assertThat(interrupted.await(5, java.util.concurrent.TimeUnit.SECONDS)).isTrue();
        verify(refreshTokenService, times(1)).revokeAllForUser(eq(userId), eq(AuthService.LOGOUT_LOCK_WAIT_LIMIT_MS), any(Runnable.class));
    }

    @Test
    @DisplayName("로그아웃 시각을 적다 난 예외는 그대로 전해진다")
    void logout_PassesOnLogoutTimeWriteFailure() {
        /* given */
        String userId = "01hqp15abcde1234567890efgh";
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        org.mockito.Mockito.doThrow(new IllegalStateException("made-up"))
                .when(valueOperations).set(anyString(), anyString(), any(Duration.class));
        runAfterRevoked();

        /* when & then */
        IllegalStateException thrown = assertThrows(IllegalStateException.class, () -> authService.logout(userId, null));
        assertThat(thrown).hasMessage("made-up");
        verify(refreshTokenService, times(1)).revokeAllForUser(eq(userId), eq(AuthService.LOGOUT_LOCK_WAIT_LIMIT_MS), any(Runnable.class));
    }

    private void runAfterRevoked() {
        doAnswer(invocation -> {
            invocation.<Runnable>getArgument(2).run();
            return null;
        }).when(refreshTokenService).revokeAllForUser(anyString(), anyLong(), any(Runnable.class));
    }

    private static UserRowLockTimeoutException lockTimeout() {
        return new UserRowLockTimeoutException(new IllegalStateException("made-up"));
    }

    @Test
    @DisplayName("로그아웃 시각은 리프레시 토큰을 끊는 일에 넘겨 그 안에서 적는다")
    void logout_RecordsLogoutTimeOnlyInsideRevocation() {
        String userId = "01hqp15abcde1234567890efgh";

        authService.logout(userId, null);

        verify(refreshTokenService).revokeAllForUser(eq(userId), anyLong(), any(Runnable.class));
        verify(stringRedisTemplate, never()).opsForValue();
    }

    @Test
    @DisplayName("사용자 행 잠금을 얻지 못한 로그아웃은 다시 시도해서 끝낸다")
    void logout_RetriesAfterLockTimeout() {
        String userId = "01hqp15abcde1234567890efgh";
        authService.logoutRetryPauseMs = 0;
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        doThrow(lockTimeout())
                .doAnswer(invocation -> {
                    invocation.<Runnable>getArgument(2).run();
                    return null;
                })
                .when(refreshTokenService).revokeAllForUser(anyString(), anyLong(), any(Runnable.class));

        authService.logout(userId, null);

        verify(refreshTokenService, times(2)).revokeAllForUser(eq(userId), anyLong(), any(Runnable.class));
        verify(valueOperations).set(eq(AuthConstants.logoutKey(userId)), anyString(), any(Duration.class));
    }

    @Test
    @DisplayName("다시 시도해도 사용자 행 잠금을 얻지 못한 로그아웃은 503으로 끝나고 로그아웃 시각을 적지 않는다")
    void logout_GivesUpAfterRetries() {
        String userId = "01hqp15abcde1234567890efgh";
        authService.logoutRetryPauseMs = 0;
        doThrow(lockTimeout()).when(refreshTokenService).revokeAllForUser(anyString(), anyLong(), any(Runnable.class));

        ZemnnniException exception = assertThrows(UserRowLockTimeoutException.class, () -> authService.logout(userId, null));

        assertThat(exception.getErrorCode()).isEqualTo(AuthErrorCode.SESSION_BUSY);
        verify(refreshTokenService, times(AuthService.LOGOUT_ATTEMPTS)).revokeAllForUser(eq(userId), anyLong(), any(Runnable.class));
        verify(stringRedisTemplate, never()).opsForValue();
    }

    @Test
    @DisplayName("로그아웃의 시도 횟수와 대기 시간은 로그아웃 시각 쓰기까지 합쳐 20초 안이다")
    void logout_WaitBudget() {
        long total = AuthService.LOGOUT_ATTEMPTS * AuthService.LOGOUT_LOCK_WAIT_LIMIT_MS
                + (AuthService.LOGOUT_ATTEMPTS - 1) * AuthService.LOGOUT_RETRY_PAUSE_MS
                + 2 * LogoutTimeRecorder.WRITE_LIMIT_MS;

        assertThat(total).isEqualTo(17_000).isLessThan(20_000);
    }

    @Test
    @DisplayName("로그아웃의 시도 횟수는 요청 하나로 합쳐서 센다. 다 쓰면 503으로 끝난다")
    void logout_CountsAttemptsOfBothUsersTogether() {
        String userId = "01hqp15abcde1234567890efgh";
        RefreshTokenService.LiveTokenOwner owner = new RefreshTokenService.LiveTokenOwner(
                "01hqp15other1234567890efgh", "made-up", java.time.LocalDateTime.of(2026, 12, 26, 12, 0));
        authService.logoutRetryPauseMs = 0;
        given(refreshTokenService.findLiveOwner("raw-refresh-token")).willReturn(Optional.of(owner));
        doThrow(lockTimeout()).doThrow(lockTimeout()).doNothing()
                .when(refreshTokenService).revokeAllForOwner(eq(owner), anyLong(), any(Runnable.class));

        assertThrows(UserRowLockTimeoutException.class, () -> authService.logout(userId, "raw-refresh-token"));

        verify(refreshTokenService, times(AuthService.LOGOUT_ATTEMPTS)).revokeAllForOwner(eq(owner), anyLong(), any(Runnable.class));
        verify(refreshTokenService, never()).revokeAllForUser(anyString(), anyLong(), any(Runnable.class));
    }

    @Test
    @DisplayName("사용자도 리프레시 토큰도 없으면 예외 없이 무시되고 Redis에 기록되지 않는다")
    void logout_InvalidToken_DoesNothing() {
        /* when & then */
        assertDoesNotThrow(() -> authService.logout(" ", null));
        verify(stringRedisTemplate, never()).opsForValue();
        verify(refreshTokenService, never()).revokeAllForUser(anyString(), anyLong(), any(Runnable.class));
    }
}
