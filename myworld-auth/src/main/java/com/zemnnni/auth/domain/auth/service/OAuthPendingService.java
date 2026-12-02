package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthConnectionResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserOauth;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.RoleCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingService
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인(OAuth) 인증 후 확인·가입 처리. 대기 정보(OAuthPendingStore)를 기준으로 기존 통합계정에 연결해 로그인하거나, 신규 통합계정을 만들어 로그인시킨다.
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class OAuthPendingService {

    /**
     * 로그인 결과. 쿠키 발급은 웹 계층(컨트롤러)이 하므로 원문 토큰을 함께 돌려준다.
     */
    public record OAuthLoginResult(String accessToken, String refreshToken, LoginResponse body) {
    }

    private final OAuthPendingStore pendingStore;
    private final UserRepository userRepository;
    private final UserOauthRepository userOauthRepository;
    private final RoleRepository roleRepository;
    private final UserRoleRepository userRoleRepository;
    private final RefreshTokenService refreshTokenService;
    private final UserRoleResolver userRoleResolver;

    public OAuthPendingService(final OAuthPendingStore pendingStore, final UserRepository userRepository,
                               final UserOauthRepository userOauthRepository, final RoleRepository roleRepository,
                               final UserRoleRepository userRoleRepository, final RefreshTokenService refreshTokenService,
                               final UserRoleResolver userRoleResolver) {
        this.pendingStore = pendingStore;
        this.userRepository = userRepository;
        this.userOauthRepository = userOauthRepository;
        this.roleRepository = roleRepository;
        this.userRoleRepository = userRoleRepository;
        this.refreshTokenService = refreshTokenService;
        this.userRoleResolver = userRoleResolver;
    }

    public OAuthPendingResponse getPending(final String token) {
        PendingEntry entry = requireEntry(token);
        return new OAuthPendingResponse(entry.status(), entry.provider(), entry.maskedEmail(),
                entry.nickname() != null ? entry.nickname() : "");
    }

    /* 기존 통합계정으로 로그인 확인: 연동 정보가 없으면 이번에 추가 */
    @Transactional
    public OAuthLoginResult confirm(final String token) {
        PendingEntry entry = requireEntry(token);
        if (!"existing".equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_USE_REGISTER);
        }
        User user = userRepository.findById(entry.userId())
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw new ZemnnniException(AuthErrorCode.ACCOUNT_DISABLED);
        }
        if (!userOauthRepository.existsByUserIdAndProvider(user.getId(), entry.provider())) {
            saveOauthLink(user.getId(), entry);
        }

        pendingStore.remove(token);
        String role = userRoleResolver.resolvePrimaryRole(user.getId());
        log.info("[OAuthPendingService] OAuth 로그인 확인 완료 - userId: {}, provider: {}", user.getId(), entry.provider());
        return loginResult(user, role);
    }

    /* 신규 통합계정 가입 후 로그인 */
    @Transactional
    public OAuthLoginResult register(final OAuthRegisterRequest request) {
        String token = request.getToken();
        String nickname = request.getNickname() != null ? request.getNickname().trim() : "";
        if (token == null || token.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_TOKEN_REQUIRED);
        }
        if (nickname.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.NICKNAME_REQUIRED);
        }

        PendingEntry entry = requireEntry(token);
        if (!"new".equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_ALREADY_LINKED);
        }

        User user = User.builder()
                .id(UlidUtils.generate())
                .nickname(nickname)
                .email(entry.email() != null && !entry.email().isBlank() ? entry.email() : null)
                .authProvider(AuthProvider.valueOf(entry.provider()))
                .oauth2Id(entry.providerUid())
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .identityVerified(YnUtils.N)
                .build();
        userRepository.save(user);
        saveOauthLink(user.getId(), entry);

        Role defaultRole = roleRepository.findByRoleName(RoleCode.USER.dbName())
                .orElseThrow(() -> new IllegalStateException("ROLE_USER가 없습니다."));
        userRoleRepository.save(UserRole.builder()
                .id(UlidUtils.generate())
                .userId(user.getId())
                .roleId(defaultRole.getId())
                .build());

        pendingStore.remove(token);
        log.info("[OAuthPendingService] 신규 OAuth 통합계정 가입 완료 - userId: {}, provider: {}", user.getId(), entry.provider());
        return loginResult(user, RoleCode.USER.value());
    }

    public List<OAuthConnectionResponse> getConnections(final String userId) {
        return userOauthRepository.findAllByUserId(userId).stream()
                .map(o -> new OAuthConnectionResponse(o.getProvider(), o.getEmail() != null ? o.getEmail() : ""))
                .toList();
    }

    /* ID/PW 로그인과 같이 액세스 토큰 + 리프레시 토큰(장수명, 세션 연장용)을 발급한다 */
    private OAuthLoginResult loginResult(final User user, final String role) {
        String accessToken = JwtUtils.generateToken(user.getId(), role);
        String refreshToken = refreshTokenService.issue(user.getId());
        return new OAuthLoginResult(accessToken, refreshToken, new LoginResponse(accessToken, UserDetailResponse.of(user, role), null));
    }

    private void saveOauthLink(final String userId, final PendingEntry entry) {
        userOauthRepository.save(UserOauth.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .provider(entry.provider())
                .providerUid(entry.providerUid())
                .email(entry.email())
                .createdAt(LocalDateTime.now())
                .build());
    }

    private PendingEntry requireEntry(final String token) {
        PendingEntry entry = pendingStore.get(token);
        if (entry == null) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        return entry;
    }
}
