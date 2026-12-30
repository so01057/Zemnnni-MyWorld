/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalService
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴(soft delete). 회원 행은 DELETED로 남기고 개인정보를 비운 뒤, 다른 서비스가 데이터를 지우도록 탈퇴 이벤트를 보낸다 (DM-1)
 */
package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.PasswordMatcher;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.dto.WithdrawalInfoResponse;
import com.zemnnni.auth.domain.user.dto.WithdrawalRequest;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.YnUtils;
import jakarta.persistence.EntityManager;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;

@Slf4j
@Service
public class UserWithdrawalService {

    public static final String STATUS_DELETED = "DELETED";
    static final String WITHDRAWN_NICKNAME = "탈퇴한 회원";
    static final String CONFIRM_TEXT = "탈퇴";
    private static final List<String> CONSEQUENCES = List.of(
            "로그인이 바로 막히고, 같은 아이디·이메일로 다시 가입할 수 있게 됩니다.",
            "Portfolio의 포트폴리오와 프로필, Invest의 증권사 키·알림 설정·관심 종목, Plan의 개인 일정 데이터가 지워집니다.",
            "혼자 쓰던 캘린더는 지워지고, 다른 멤버가 있는 내 캘린더는 가장 먼저 참여한 멤버에게 넘어갑니다.",
            "공유 캘린더에 남긴 일정과 댓글은 남고, 작성자는 \"탈퇴한 회원\"으로 보입니다.",
            "되돌릴 수 없습니다.");

    private final UserRepository userRepository;
    private final UserRoleRepository userRoleRepository;
    private final UserOauthRepository userOauthRepository;
    private final RefreshTokenRepository refreshTokenRepository;
    private final UserPreferenceRepository userPreferenceRepository;
    private final UserAppIconRepository userAppIconRepository;
    private final TossVerificationRepository tossVerificationRepository;
    private final LogoutTimeRecorder logoutTimeRecorder;
    private final PasswordEncoder passwordEncoder;
    private final LoginAttemptLimiter loginAttemptLimiter;
    private final UserRowLock userRowLock;
    private final EntityManager entityManager;
    private final LastAdminGuard lastAdminGuard;
    private final ApiKeyService apiKeyService;

    public UserWithdrawalService(UserRepository userRepository, UserRoleRepository userRoleRepository,
                                 UserOauthRepository userOauthRepository, RefreshTokenRepository refreshTokenRepository,
                                 UserPreferenceRepository userPreferenceRepository, UserAppIconRepository userAppIconRepository,
                                 TossVerificationRepository tossVerificationRepository, LogoutTimeRecorder logoutTimeRecorder,
                                 PasswordEncoder passwordEncoder, LoginAttemptLimiter loginAttemptLimiter,
                                 UserRowLock userRowLock, EntityManager entityManager, LastAdminGuard lastAdminGuard,
                                 ApiKeyService apiKeyService) {
        this.userRepository = userRepository;
        this.userRoleRepository = userRoleRepository;
        this.userOauthRepository = userOauthRepository;
        this.refreshTokenRepository = refreshTokenRepository;
        this.userPreferenceRepository = userPreferenceRepository;
        this.userAppIconRepository = userAppIconRepository;
        this.tossVerificationRepository = tossVerificationRepository;
        this.logoutTimeRecorder = logoutTimeRecorder;
        this.passwordEncoder = passwordEncoder;
        this.loginAttemptLimiter = loginAttemptLimiter;
        this.userRowLock = userRowLock;
        this.entityManager = entityManager;
        this.lastAdminGuard = lastAdminGuard;
        this.apiKeyService = apiKeyService;
    }

    /* 본인 탈퇴 화면에 보여 줄 내용. 비밀번호로 가입한 계정만 비밀번호를 다시 묻는다(소셜로만 가입한 계정은 비밀번호가 없다) */
    @Transactional(readOnly = true)
    public WithdrawalInfoResponse getSelfWithdrawalInfo(final String userId) {
        User user = findActive(userId);
        return new WithdrawalInfoResponse(PasswordMatcher.hasPassword(user.getPassword()),CONFIRM_TEXT, CONSEQUENCES);
    }

    /* 본인 탈퇴. 확인 문구와(비밀번호가 있으면) 비밀번호를 확인한 뒤 관리자 탈퇴와 같은 처리를 한다 */
    @Transactional
    public void withdrawSelf(final String userId, final WithdrawalRequest request) {
        User user = findActive(userId);
        String confirm = request == null || request.getConfirmText() == null ? "" : request.getConfirmText().trim();
        if (!CONFIRM_TEXT.equals(confirm)) {
            throw new ZemnnniException(AuthErrorCode.WITHDRAWAL_CONFIRM_REQUIRED, CONFIRM_TEXT);
        }
        if (PasswordMatcher.hasPassword(user.getPassword())) {
            checkPassword(user, request.getPassword());
        }
        withdraw(userId);
        log.info("[UserWithdrawalService] 본인 탈퇴 - userId: {}", userId);
    }

    /* 로그인과 같은 수로 센다. 잇달아 틀렸으면 견주지 않고 거절한다. 빈 값은 견줄 것이 없어 세지 않는다 */
    private void checkPassword(final User user, final String password) {
        if (password == null || password.isEmpty()) {
            throw new ZemnnniException(AuthErrorCode.WITHDRAWAL_PASSWORD_MISMATCH);
        }
        final String countedId = user.getLoginId() == null ? user.getId() : user.getLoginId();
        try (LoginAttemptLimiter.Attempt attempt = loginAttemptLimiter.begin(countedId)) {
            if (!PasswordMatcher.matches(passwordEncoder, password, user.getPassword())) {
                attempt.failed(user.getId());
                throw new ZemnnniException(AuthErrorCode.WITHDRAWAL_PASSWORD_MISMATCH);
            }
            attempt.succeeded(user.getId());
        }
    }

    private User findActive(final String userId) {
        return userRepository.findById(userId)
                .filter(u -> !STATUS_DELETED.equals(u.getStatus()))
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
    }

    /* 관리자가 회원을 탈퇴시킨다. 자기 계정은 여기서 탈퇴시킬 수 없다(본인 탈퇴 화면을 쓴다) */
    @Transactional
    public void withdrawByAdmin(final String userId, final String requesterId) {
        if (userId.equals(requesterId)) {
            throw new ZemnnniException(AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);
        }
        withdraw(userId);
    }

    /**
     * 회원을 탈퇴시킨다. 이미 탈퇴한 회원이면 아무것도 하지 않는다.
     * 로그인 ID·이메일·소셜 ID를 비워 같은 값으로 다시 가입할 수 있게 하고, 닉네임은 다른 서비스 화면(댓글 작성자 등)에 보일 이름으로 바꾼다.
     * 다른 서비스 데이터는 UserWithdrawalPublisher가 보내는 이벤트로 각 서비스가 지운다.
     * 갱신, 전체 끊기와 같이 사용자 행을 먼저 잠근다. 제한 시간 안에 잠그지 못하면 아무것도 지우지 않고 503(AUTH048)으로 끝난다.
     * 마지막 남은 관리자면 아무것도 지우지 않고 409(AUTH052)로 끝난다.
     */
    @Transactional
    public void withdraw(final String userId) {
        final long lockStartedAt = System.nanoTime();
        userRowLock.lockUser(userId);
        User user = userRepository.findById(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        /* 잠근 뒤의 값으로 이미 탈퇴했는지 본다 */
        entityManager.refresh(user);
        if (STATUS_DELETED.equals(user.getStatus())) {
            log.info("[UserWithdrawalService] 이미 탈퇴한 회원 - userId: {}", userId);
            return;
        }
        lastAdminGuard.requireAnotherAdmin(user, lockStartedAt);

        userRoleRepository.deleteByUserId(userId);
        userOauthRepository.deleteAllByUserId(userId);
        refreshTokenRepository.deleteAllByUserId(userId);
        userPreferenceRepository.deleteAllByUserId(userId);
        tossVerificationRepository.deleteAllByUserId(userId);
        apiKeyService.deleteKeysOfWithdrawnUser(userId);
        userAppIconRepository.orphanAllByUserId(userId, IconStatus.ACTIVE.value(), IconStatus.ORPHANED.value(), LocalDateTime.now());

        user.setStatus(STATUS_DELETED);
        user.setUseYn(YnUtils.N);
        user.setLoginId(null);
        user.setPassword(null);
        user.setEmail(null);
        user.setEmailVerifiedYn(YnUtils.N);
        user.setOauth2Id(null);
        user.setNickname(WITHDRAWN_NICKNAME);
        user.setIdentityVerified(YnUtils.N);
        user.setWithdrawnDt(LocalDateTime.now());
        user.setWithdrawalSentYn(YnUtils.N);
        userRepository.save(user);

        revokeIssuedTokens(userId);
        log.info("[UserWithdrawalService] 회원 탈퇴 처리 완료 - userId: {}", userId);
    }

    /* 이미 발급된 액세스 토큰도 바로 막는다(통합 로그아웃과 같은 표식). Redis가 없거나 제한 시간 안에 답하지 않아도 탈퇴는 진행하고, 토큰은 만료로 끝난다 */
    private void revokeIssuedTokens(final String userId) {
        try {
            logoutTimeRecorder.record(userId);
        } catch (Exception e) {
            log.warn("[UserWithdrawalService] 탈퇴 회원 토큰 차단 표식 기록 실패 - userId: {}, message: {}", userId, e.getMessage());
        }
    }
}
