/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalService
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴(soft delete). 회원 행은 DELETED로 남기고 개인정보를 비운 뒤, 다른 서비스가 데이터를 지우도록 탈퇴 이벤트를 보낸다 (DM-1)
 */
package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.constants.AuthConstants;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.Duration;
import java.time.LocalDateTime;

@Slf4j
@Service
public class UserWithdrawalService {

    public static final String STATUS_DELETED = "DELETED";
    static final String WITHDRAWN_NICKNAME = "탈퇴한 회원";

    private final UserRepository userRepository;
    private final UserRoleRepository userRoleRepository;
    private final UserOauthRepository userOauthRepository;
    private final RefreshTokenRepository refreshTokenRepository;
    private final UserPreferenceRepository userPreferenceRepository;
    private final UserAppIconRepository userAppIconRepository;
    private final TossVerificationRepository tossVerificationRepository;
    private final StringRedisTemplate stringRedisTemplate;

    public UserWithdrawalService(UserRepository userRepository, UserRoleRepository userRoleRepository,
                                 UserOauthRepository userOauthRepository, RefreshTokenRepository refreshTokenRepository,
                                 UserPreferenceRepository userPreferenceRepository, UserAppIconRepository userAppIconRepository,
                                 TossVerificationRepository tossVerificationRepository, StringRedisTemplate stringRedisTemplate) {
        this.userRepository = userRepository;
        this.userRoleRepository = userRoleRepository;
        this.userOauthRepository = userOauthRepository;
        this.refreshTokenRepository = refreshTokenRepository;
        this.userPreferenceRepository = userPreferenceRepository;
        this.userAppIconRepository = userAppIconRepository;
        this.tossVerificationRepository = tossVerificationRepository;
        this.stringRedisTemplate = stringRedisTemplate;
    }

    /**
     * 회원을 탈퇴시킨다. 이미 탈퇴한 회원이면 아무것도 하지 않는다.
     * 로그인 ID·이메일·소셜 ID를 비워 같은 값으로 다시 가입할 수 있게 하고, 닉네임은 다른 서비스 화면(댓글 작성자 등)에 보일 이름으로 바꾼다.
     * 다른 서비스 데이터는 UserWithdrawalPublisher가 보내는 이벤트로 각 서비스가 지운다.
     */
    @Transactional
    public void withdraw(final String userId) {
        User user = userRepository.findById(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        if (STATUS_DELETED.equals(user.getStatus())) {
            log.info("[UserWithdrawalService] 이미 탈퇴한 회원 - userId: {}", userId);
            return;
        }

        userRoleRepository.deleteByUserId(userId);
        userOauthRepository.deleteAllByUserId(userId);
        refreshTokenRepository.deleteAllByUserId(userId);
        userPreferenceRepository.deleteAllByUserId(userId);
        tossVerificationRepository.deleteAllByUserId(userId);
        userAppIconRepository.orphanAllByUserId(userId, IconStatus.ACTIVE.value(), IconStatus.ORPHANED.value(), LocalDateTime.now());

        user.setStatus(STATUS_DELETED);
        user.setUseYn(YnUtils.N);
        user.setLoginId(null);
        user.setPassword(null);
        user.setEmail(null);
        user.setOauth2Id(null);
        user.setNickname(WITHDRAWN_NICKNAME);
        user.setIdentityVerified(YnUtils.N);
        user.setWithdrawnDt(LocalDateTime.now());
        user.setWithdrawalSentYn(YnUtils.N);
        userRepository.save(user);

        revokeIssuedTokens(userId);
        log.info("[UserWithdrawalService] 회원 탈퇴 처리 완료 - userId: {}", userId);
    }

    /* 이미 발급된 액세스 토큰도 바로 막는다(통합 로그아웃과 같은 표식). Redis가 없어도 탈퇴는 진행하고, 토큰은 만료로 끝난다 */
    private void revokeIssuedTokens(final String userId) {
        try {
            stringRedisTemplate.opsForValue().set(AuthConstants.logoutKey(userId),
                    String.valueOf(System.currentTimeMillis()), Duration.ofMillis(JwtUtils.getExpirationTimeMs()));
        } catch (Exception e) {
            log.warn("[UserWithdrawalService] 탈퇴 회원 토큰 차단 표식 기록 실패 - userId: {}, message: {}", userId, e.getMessage());
        }
    }
}
