package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.exception.ZemnnniException;
import jakarta.persistence.EntityManager;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.security.crypto.password.PasswordEncoder;
import com.zemnnni.auth.domain.user.dto.WithdrawalRequest;
import com.zemnnni.auth.global.exception.AuthErrorCode;

import java.time.Duration;
import java.time.LocalDateTime;
import java.util.Optional;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.junit.jupiter.api.Assertions.assertTimeoutPreemptively;
import static org.mockito.Mockito.doAnswer;
import static org.mockito.Mockito.doThrow;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalServiceTest
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴가 회원 행을 지우지 않고 DELETED로 바꾸며 개인정보·딸린 행을 정리하고 토큰을 막는지 검증 (DM-1)
 */
@ExtendWith(MockitoExtension.class)
class UserWithdrawalServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private UserRepository userRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserOauthRepository userOauthRepository;
    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private UserPreferenceRepository userPreferenceRepository;
    @Mock private UserAppIconRepository userAppIconRepository;
    @Mock private TossVerificationRepository tossVerificationRepository;
    @Mock private StringRedisTemplate stringRedisTemplate;
    @Mock private ValueOperations<String, String> valueOperations;
    @Mock private PasswordEncoder passwordEncoder;
    @Mock private UserRowLock userRowLock;
    @Mock private EntityManager entityManager;
    @Mock private LastAdminGuard lastAdminGuard;
    @Mock private ApiKeyService apiKeyService;

    private final LoginAttemptLimiter loginAttemptLimiter = new LoginAttemptLimiter();
    private UserWithdrawalService service;

    @BeforeEach
    void setUp() {
        service = serviceWithWriteLimit(LogoutTimeRecorder.WRITE_LIMIT_MS);
    }

    private UserWithdrawalService serviceWithWriteLimit(final long writeLimitMs) {
        return new UserWithdrawalService(userRepository, userRoleRepository, userOauthRepository, refreshTokenRepository,
                userPreferenceRepository, userAppIconRepository, tossVerificationRepository,
                LogoutTimeRecorder.withWriteLimit(stringRedisTemplate, writeLimitMs), passwordEncoder, loginAttemptLimiter,
                userRowLock, entityManager, lastAdminGuard, apiKeyService);
    }

    @Test
    @DisplayName("로그아웃 시각을 적는 일이 제한 시간 안에 끝나지 않으면 그만두고 탈퇴는 끝까지 한다")
    void withdrawsWhenLogoutTimeWriteDoesNotFinish() throws Exception {
        User user = active("hash");
        CountDownLatch interrupted = new CountDownLatch(1);
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);
        doAnswer(invocation -> {
            try {
                new CountDownLatch(1).await(30, TimeUnit.SECONDS);
            } catch (InterruptedException e) {
                interrupted.countDown();
            }
            return null;
        }).when(valueOperations).set(anyString(), anyString(), any(Duration.class));

        assertTimeoutPreemptively(Duration.ofSeconds(5), () -> serviceWithWriteLimit(100).withdraw(USER_ID));

        assertThat(interrupted.await(5, TimeUnit.SECONDS)).isTrue();
        assertThat(user.getStatus()).isEqualTo("DELETED");
        verify(userRepository).save(user);
    }

    @Test
    @DisplayName("로그아웃 시각을 적다 예외가 나도 탈퇴는 끝까지 한다")
    void withdrawsWhenLogoutTimeWriteFails() {
        User user = active("hash");
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(stringRedisTemplate.opsForValue()).willThrow(new IllegalStateException("made-up"));

        service.withdraw(USER_ID);

        assertThat(user.getStatus()).isEqualTo("DELETED");
    }

    @Test
    @DisplayName("회원 행은 남기고 DELETED로 바꾸며 로그인 수단과 개인정보를 비운다")
    void softDeletesAndClearsPersonalData() {
        User user = User.builder().id(USER_ID).loginId("u1").password("hash").email("a@b.c").oauth2Id("g-1")
                .nickname("하나").status("ACTIVE").useYn("Y").identityVerified("Y").build();
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);

        service.withdraw(USER_ID);

        assertThat(user.getStatus()).isEqualTo("DELETED");
        assertThat(user.getUseYn()).isEqualTo("N");
        assertThat(user.getLoginId()).isNull();
        assertThat(user.getPassword()).isNull();
        assertThat(user.getEmail()).isNull();
        assertThat(user.getEmailVerifiedYn()).isEqualTo("N");
        assertThat(user.getOauth2Id()).isNull();
        assertThat(user.getNickname()).isEqualTo("탈퇴한 회원");
        assertThat(user.getIdentityVerified()).isEqualTo("N");
        assertThat(user.getWithdrawnDt()).isNotNull();
        assertThat(user.getWithdrawalSentYn()).isEqualTo("N");
        verify(userRepository).save(user);
        verify(userRepository, never()).delete(any());
    }

    @Test
    @DisplayName("소셜 연동·리프레시 토큰·설정·본인인증 이력을 지우고 아이콘은 정리 대상으로 돌리며 발급된 토큰을 막는다")
    void clearsLinkedRowsAndRevokesTokens() {
        User user = User.builder().id(USER_ID).loginId("u1").nickname("하나").status("ACTIVE").useYn("Y").build();
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);

        service.withdraw(USER_ID);

        verify(userRoleRepository).deleteByUserId(USER_ID);
        verify(userOauthRepository).deleteAllByUserId(USER_ID);
        verify(refreshTokenRepository).deleteAllByUserId(USER_ID);
        verify(userPreferenceRepository).deleteAllByUserId(USER_ID);
        verify(tossVerificationRepository).deleteAllByUserId(USER_ID);
        verify(userAppIconRepository).orphanAllByUserId(eq(USER_ID), eq("ACTIVE"), eq("ORPHANED"), any(LocalDateTime.class));
        verify(valueOperations).set(eq("auth:logout:" + USER_ID), anyString(), any(Duration.class));
    }

    @Test
    @DisplayName("비밀번호를 견준 뒤 사용자 행을 잠그고, 다시 읽은 다음 지운다")
    void locksUserRowBeforeDeleting() {
        User user = active("hash");
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(passwordEncoder.matches("pw", "hash")).willReturn(true);
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);

        service.withdrawSelf(USER_ID, new WithdrawalRequest("pw", "탈퇴"));

        InOrder order = inOrder(passwordEncoder, userRowLock, entityManager, userRoleRepository, refreshTokenRepository);
        order.verify(passwordEncoder).matches("pw", "hash");
        order.verify(userRowLock).lockUser(USER_ID);
        order.verify(entityManager).refresh(user);
        order.verify(userRoleRepository).deleteByUserId(USER_ID);
        order.verify(refreshTokenRepository).deleteAllByUserId(USER_ID);
    }

    @Test
    @DisplayName("사용자 행을 잠그지 못하면 AUTH048이고 아무것도 지우지 않는다")
    void stopsWhenUserRowIsBusy() {
        doThrow(new UserRowLockTimeoutException(new IllegalStateException("made-up"))).when(userRowLock).lockUser(USER_ID);

        assertThatThrownBy(() -> service.withdraw(USER_ID))
                .extracting("errorCode").isEqualTo(AuthErrorCode.SESSION_BUSY);

        verifyNoInteractions(userRoleRepository, userOauthRepository, refreshTokenRepository, userPreferenceRepository,
                userAppIconRepository, tossVerificationRepository, stringRedisTemplate);
    }

    @Test
    @DisplayName("마지막 관리자는 관리자 탈퇴로도 본인 탈퇴로도 AUTH052이고 아무것도 지우지 않는다")
    void lastAdminStays() {
        User user = active(null);
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        doThrow(new ZemnnniException(AuthErrorCode.LAST_ADMIN_REQUIRED)).when(lastAdminGuard).requireAnotherAdmin(eq(user), anyLong());

        assertThatThrownBy(() -> service.withdrawByAdmin(USER_ID, "01hqp15admin00000000000000"))
                .extracting("errorCode").isEqualTo(AuthErrorCode.LAST_ADMIN_REQUIRED);
        assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest(null, "탈퇴")))
                .extracting("errorCode").isEqualTo(AuthErrorCode.LAST_ADMIN_REQUIRED);

        assertThat(user.getStatus()).isEqualTo("ACTIVE");
        verify(userRepository, never()).save(any());
        verifyNoInteractions(userRoleRepository, userOauthRepository, refreshTokenRepository, userPreferenceRepository,
                userAppIconRepository, tossVerificationRepository, stringRedisTemplate);
    }

    @Test
    @DisplayName("관리자 탈퇴로 자기 계정을 고르면 잠그지도 읽지도 않고 AUTH051")
    void adminCannotWithdrawOwnAccount() {
        assertThatThrownBy(() -> service.withdrawByAdmin(USER_ID, USER_ID))
                .extracting("errorCode").isEqualTo(AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);

        verifyNoInteractions(userRowLock, userRepository, userRoleRepository, refreshTokenRepository);
    }

    @Test
    @DisplayName("이미 탈퇴한 회원이면 아무것도 바꾸지 않는다")
    void alreadyWithdrawnIsNoop() {
        User user = User.builder().id(USER_ID).nickname("탈퇴한 회원").status("DELETED").useYn("N").build();
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));

        service.withdraw(USER_ID);

        verify(userRepository, never()).save(any());
        verify(userOauthRepository, never()).deleteAllByUserId(anyString());
    }

    @Test
    @DisplayName("없는 회원이면 AUTH009")
    void missingUser() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.empty());

        assertThatThrownBy(() -> service.withdraw(USER_ID)).isInstanceOf(ZemnnniException.class);
        verify(userOauthRepository, never()).deleteAllByUserId(anyString());
    }

    @Test
    @DisplayName("본인 탈퇴: 확인 문구가 다르면 AUTH042이고 아무것도 지우지 않는다")
    void selfWithdrawRequiresConfirmText() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(active("hash")));

        assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest("pw", "네")))
                .isInstanceOf(ZemnnniException.class)
                .extracting("errorCode").isEqualTo(AuthErrorCode.WITHDRAWAL_CONFIRM_REQUIRED);
        verify(userRepository, never()).save(any());
    }

    @Test
    @DisplayName("본인 탈퇴: 비밀번호가 있는 계정은 비밀번호가 틀리면 AUTH041")
    void selfWithdrawChecksPassword() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(active("hash")));
        given(passwordEncoder.matches("wrong", "hash")).willReturn(false);

        assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest("wrong", "탈퇴")))
                .isInstanceOf(ZemnnniException.class)
                .extracting("errorCode").isEqualTo(AuthErrorCode.WITHDRAWAL_PASSWORD_MISMATCH);
        verify(userRepository, never()).save(any());
    }

    @Test
    @DisplayName("본인 탈퇴: 비밀번호가 있는 계정은 비밀번호 값이 비면 AUTH041")
    void selfWithdrawRejectsMissingPassword() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(active("hash")));

        for (String missing : new String[] {null, ""}) {
            assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest(missing, "탈퇴")))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting("errorCode").isEqualTo(AuthErrorCode.WITHDRAWAL_PASSWORD_MISMATCH);
        }
        verify(passwordEncoder, never()).matches(any(), any());
        verify(userRepository, never()).save(any());
    }

    @Test
    @DisplayName("본인 탈퇴: 비밀번호를 20번 틀리면 맞는 비밀번호도 견주지 않고 AUTH050이고, 로그인과 같은 수로 센다")
    void selfWithdrawIsLimitedWithLogin() {
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(active("hash")));
        given(passwordEncoder.matches("wrong", "hash")).willReturn(false);
        for (int i = 0; i < LoginAttemptLimiter.MAX_FAILURES; i++) {
            assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest("wrong", "탈퇴")))
                    .extracting("errorCode").isEqualTo(AuthErrorCode.WITHDRAWAL_PASSWORD_MISMATCH);
        }

        assertThatThrownBy(() -> service.withdrawSelf(USER_ID, new WithdrawalRequest("pw", "탈퇴")))
                .extracting("errorCode").isEqualTo(AuthErrorCode.TOO_MANY_LOGIN_ATTEMPTS);
        assertThatThrownBy(() -> loginAttemptLimiter.begin("U1"))
                .extracting("errorCode").isEqualTo(AuthErrorCode.TOO_MANY_LOGIN_ATTEMPTS);
        verify(passwordEncoder, never()).matches("pw", "hash");
        verify(userRepository, never()).save(any());
    }

    @Test
    @DisplayName("본인 탈퇴: 비밀번호와 확인 문구가 맞으면 탈퇴한다")
    void selfWithdrawWithPassword() {
        User user = active("hash");
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(passwordEncoder.matches("pw", "hash")).willReturn(true);
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);

        service.withdrawSelf(USER_ID, new WithdrawalRequest("pw", " 탈퇴 "));

        assertThat(user.getStatus()).isEqualTo("DELETED");
    }

    @Test
    @DisplayName("본인 탈퇴: 소셜로만 가입해 비밀번호가 없는 계정은 확인 문구만으로 탈퇴한다")
    void selfWithdrawSocialOnly() {
        User user = active(null);
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));
        given(stringRedisTemplate.opsForValue()).willReturn(valueOperations);

        assertThat(service.getSelfWithdrawalInfo(USER_ID).isPasswordRequired()).isFalse();
        service.withdrawSelf(USER_ID, new WithdrawalRequest(null, "탈퇴"));

        assertThat(user.getStatus()).isEqualTo("DELETED");
        verify(passwordEncoder, never()).matches(any(), any());
    }

    private static User active(String passwordHash) {
        return User.builder().id(USER_ID).loginId("u1").password(passwordHash).nickname("하나").status("ACTIVE").useYn("Y").build();
    }
}
