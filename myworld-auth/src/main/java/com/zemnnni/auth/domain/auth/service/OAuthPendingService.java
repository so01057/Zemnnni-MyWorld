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
import org.hibernate.exception.ConstraintViolationException;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingService
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인(OAuth) 인증 후 확인·가입 처리. 대기 정보(OAuthPendingStore)를 기준으로 이미 이어진 통합계정으로 로그인하거나, 신규 통합계정을 만들어 로그인시킨다. 이메일이 같다는 이유로 기존 계정에 잇지 않는다.
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class OAuthPendingService {

    /* auth_users.email의 unique 제약 이름 (V3 마이그레이션) */
    static final String EMAIL_UNIQUE_CONSTRAINT = "uq_auth_users_email";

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

    public OAuthPendingResponse getPending(final String token, final String browserKey) {
        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        return new OAuthPendingResponse(entry.status(), entry.provider(), entry.maskedEmail(),
                entry.nickname() != null ? entry.nickname() : "");
    }

    /* 이미 이어진 소셜 계정의 로그인 확인. 여기서 새 연동을 만들지 않는다(이메일이 같다는 이유로 잇지 않는다) */
    @Transactional
    public OAuthLoginResult confirm(final String token, final String browserKey) {
        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        if (!OAuthPendingStore.STATUS_EXISTING.equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_USE_REGISTER);
        }
        User user = userRepository.findById(entry.userId())
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw new ZemnnniException(AuthErrorCode.ACCOUNT_DISABLED);
        }
        /* 저장된 연동(provider + provider의 사용자 id)이 지금도 이 계정의 것인지 다시 본다 */
        boolean linked = userOauthRepository.findByProviderAndProviderUid(entry.provider(), entry.providerUid())
                .filter(link -> user.getId().equals(link.getUserId()))
                .isPresent();
        if (!linked) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }

        consume(token, browserKey);
        String role = userRoleResolver.resolvePrimaryRole(user.getId());
        log.info("[OAuthPendingService] OAuth 로그인 확인 완료 - userId: {}, provider: {}", user.getId(), entry.provider());
        return loginResult(user, role);
    }

    /* 신규 통합계정 가입 후 로그인 */
    @Transactional
    public OAuthLoginResult register(final OAuthRegisterRequest request, final String browserKey) {
        String token = request.getToken();
        String nickname = request.getNickname() != null ? request.getNickname().trim() : "";
        if (token == null || token.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_TOKEN_REQUIRED);
        }
        if (nickname.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.NICKNAME_REQUIRED);
        }

        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        if (!OAuthPendingStore.STATUS_NEW.equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_ALREADY_LINKED);
        }
        /* 대기 중에 다른 곳에서 먼저 가입·연동됐을 수 있다 */
        if (userOauthRepository.findByProviderAndProviderUid(entry.provider(), entry.providerUid()).isPresent()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_ALREADY_LINKED);
        }
        String email = verifiedEmail(entry);
        if (email != null && userRepository.findByEmail(email).isPresent()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        consume(token, browserKey);

        User user = User.builder()
                .id(UlidUtils.generate())
                .nickname(nickname)
                .email(email)
                .authProvider(AuthProvider.valueOf(entry.provider()))
                .oauth2Id(entry.providerUid())
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .identityVerified(YnUtils.N)
                .build();
        insertUser(user);
        saveOauthLink(user.getId(), entry, email);

        Role defaultRole = roleRepository.findByRoleName(RoleCode.USER.dbName())
                .orElseThrow(() -> new IllegalStateException("ROLE_USER가 없습니다."));
        userRoleRepository.save(UserRole.builder()
                .id(UlidUtils.generate())
                .userId(user.getId())
                .roleId(defaultRole.getId())
                .build());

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

    /* 소셜 쪽이 확인했다고 알려 준 이메일만 계정과 연동에 저장한다. 그래서 이 뒤에 저장된 이메일은 "소셜 쪽이 확인한 이메일"이다.
       확인되지 않은 이메일은 저장하지 않는다(auth_users.email은 NULL을 허용하고 unique는 NULL끼리 부딪히지 않는다) */
    private String verifiedEmail(final PendingEntry entry) {
        boolean usable = entry.emailVerified() && entry.email() != null && !entry.email().isBlank();
        return usable ? entry.email() : null;
    }

    /* 위에서 같은 이메일이 없는 것을 보았어도, 같은 이메일의 가입이 동시에 오면 unique 제약에서 하나가 막힌다.
       바로 flush해서 여기서 잡고, 이미 가입된 이메일일 때와 같은 응답으로 바꾼다. 예외 문구에는 이메일이 들어 있어 로그에 남기지 않는다 */
    private void insertUser(final User user) {
        try {
            userRepository.saveAndFlush(user);
        } catch (DataIntegrityViolationException e) {
            if (user.getEmail() != null && isEmailUniqueViolation(e)) {
                log.info("[OAuthPendingService] 같은 이메일의 가입이 먼저 끝나 가입을 거절 - provider: {}", user.getAuthProvider());
                throw new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE);
            }
            throw e;
        }
    }

    private boolean isEmailUniqueViolation(final DataIntegrityViolationException e) {
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            if (cause instanceof ConstraintViolationException violation && violation.getConstraintName() != null) {
                return EMAIL_UNIQUE_CONSTRAINT.equalsIgnoreCase(violation.getConstraintName());
            }
        }
        return false;
    }

    private void saveOauthLink(final String userId, final PendingEntry entry, final String email) {
        userOauthRepository.save(UserOauth.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .provider(entry.provider())
                .providerUid(entry.providerUid())
                .email(email)
                .createdAt(LocalDateTime.now())
                .build());
    }

    /* 토큰이 없거나, 만료됐거나, 이 브라우저의 것이 아니면 모두 같은 응답이다 */
    private PendingEntry requireEntry(final String token, final String browserKey) {
        PendingEntry entry = pendingStore.get(token, browserKey);
        if (entry == null) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        return entry;
    }

    /* 찾고 지우기를 한 번에 한다. 같은 토큰의 동시 요청 가운데 하나만 여기를 지난다 */
    private void consume(final String token, final String browserKey) {
        if (pendingStore.consume(token, browserKey) == null) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
    }

    /* 같은 이메일의 통합계정이 있는데 이 소셜 계정은 거기에 이어져 있지 않다. 로그인도 연동도 가입도 하지 않는다 */
    private void rejectEmailInUse(final PendingEntry entry) {
        if (OAuthPendingStore.STATUS_EMAIL_IN_USE.equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
    }
}
