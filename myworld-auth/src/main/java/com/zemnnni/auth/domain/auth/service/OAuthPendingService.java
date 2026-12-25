package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthConnectionResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthEmailLink;
import com.zemnnni.auth.domain.auth.oauth2.OAuthEmailLink.Reject;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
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
import com.zemnnni.auth.global.validation.InputText;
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

import java.time.Instant;
import java.time.LocalDateTime;
import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingService
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인(OAuth) 인증 후 확인·가입 처리. 대기 정보(OAuthPendingStore)를 기준으로 이미 이어진 통합계정으로 로그인하거나, 신규 통합계정을 만들어 로그인시킨다. 같은 이메일의 기존 계정에는 양쪽 다 확인된 이메일이고 사용자가 확인 화면에서 눌렀을 때만 잇는다(T-66b).
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class OAuthPendingService {

    private static final int NICKNAME_MAX_LENGTH = 50;

    /* auth_users.email의 unique 제약 이름 (V3 마이그레이션) */
    static final String EMAIL_UNIQUE_CONSTRAINT = "uq_auth_users_email";
    /* auth_users의 lower(btrim(email)) unique 인덱스 이름 (V9 마이그레이션). 앞뒤 공백·대소문자만 다른 이메일이 여기에 걸린다 */
    static final String EMAIL_LOWER_UNIQUE_INDEX = "uq_auth_users_email_lower";
    /* 거절 로그의 머리말 */
    private static final String LOGIN_CONFIRM = "소셜 로그인 확인";
    private static final String LINK_CONFIRM = "소셜 계정 잇기 확인";
    private static final String PENDING_REQUEST = "소셜 로그인 대기 요청";
    /* auth_user_oauth의 (provider, provider_uid) unique 제약 이름 (V1 마이그레이션) */
    static final String OAUTH_UID_UNIQUE_CONSTRAINT = "uq_user_oauth_provider_uid";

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
    private final UserRowLock userRowLock;

    public OAuthPendingService(final OAuthPendingStore pendingStore, final UserRepository userRepository,
                               final UserOauthRepository userOauthRepository, final RoleRepository roleRepository,
                               final UserRoleRepository userRoleRepository, final RefreshTokenService refreshTokenService,
                               final UserRoleResolver userRoleResolver, final UserRowLock userRowLock) {
        this.pendingStore = pendingStore;
        this.userRepository = userRepository;
        this.userOauthRepository = userOauthRepository;
        this.roleRepository = roleRepository;
        this.userRoleRepository = userRoleRepository;
        this.refreshTokenService = refreshTokenService;
        this.userRoleResolver = userRoleResolver;
        this.userRowLock = userRowLock;
    }

    public OAuthPendingResponse getPending(final String token, final String browserKey) {
        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        /* 잇기 확인 화면에는 가린 이메일과 어느 소셜인지만 보인다 */
        boolean link = OAuthPendingStore.STATUS_LINK.equals(entry.status());
        return new OAuthPendingResponse(entry.status(), entry.provider(), entry.maskedEmail(),
                link || entry.nickname() == null ? "" : entry.nickname());
    }

    /* 사용자가 확인 화면에서 누른 뒤의 처리.
       existing: 이미 이어진 소셜 계정의 로그인 확인. 새 연동을 만들지 않는다.
       link: 같은 이메일의 통합계정에 이 소셜 계정을 잇고 로그인(조건은 linkAndLogin에서 다시 본다) */
    @Transactional
    public OAuthLoginResult confirm(final String token, final String browserKey) {
        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        if (OAuthPendingStore.STATUS_LINK.equals(entry.status())) {
            return linkAndLogin(entry, token, browserKey);
        }
        if (!OAuthPendingStore.STATUS_EXISTING.equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_USE_REGISTER);
        }
        User user = userRepository.findById(requireUserId(entry))
                .orElseThrow(() -> rejected(LOGIN_CONFIRM, entry, Reject.ACCOUNT_NOT_FOUND, AuthErrorCode.USER_NOT_FOUND));
        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw rejected(LOGIN_CONFIRM, entry, Reject.ACCOUNT_DISABLED, AuthErrorCode.ACCOUNT_DISABLED);
        }
        /* 저장된 연동(provider + provider의 사용자 id)이 지금도 이 계정의 것인지 다시 본다 */
        boolean linked = userOauthRepository.findByProviderAndProviderUid(entry.provider(), entry.providerUid())
                .filter(link -> user.getId().equals(link.getUserId()))
                .isPresent();
        if (!linked) {
            throw rejected(LOGIN_CONFIRM, entry, Reject.LINK_NOT_FOUND, AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }

        consume(token, browserKey);
        markEmailVerifiedIfConfirmed(user, entry);
        String role = userRoleResolver.resolvePrimaryRole(user.getId());
        log.info("[OAuthPendingService] OAuth 로그인 확인 완료 - userId: {}, provider: {}", user.getId(), entry.provider());
        return loginResult(user, role);
    }

    /* 이미 이어진 소셜 계정으로 로그인할 때, 소셜 쪽이 이메일을 확인했다고 알려 주고 그 이메일이 계정에 저장된 이메일과 같으면
       표식(email_verified_yn)을 Y로 올린다. V7 전에 만들어져 N으로 남은 소셜 가입 계정이 이 길로 Y가 된다.
       확인됨이 아니거나 이메일이 다르면 그대로 둔다. Y를 N으로 내리지 않고, 비어 있는 이메일을 채우지도 않는다.
       아이디·비밀번호 계정은 올리지 않는다(이메일로 잇는 대상이 아니다) */
    private void markEmailVerifiedIfConfirmed(final User user, final PendingEntry entry) {
        if (!entry.emailVerified() || YnUtils.Y.equals(user.getEmailVerifiedYn())
                || user.getAuthProvider() == AuthProvider.LOCAL || !OAuthEmailLink.isUsable(user)
                || !OAuthEmailLink.sameEmail(entry.email(), user.getEmail())) {
            return;
        }
        int updated = userRepository.markEmailVerified(user.getId(), OAuthEmailLink.normalize(user.getEmail()), AuthProvider.LOCAL);
        if (updated > 0) {
            log.info("[OAuthPendingService] 소셜 쪽이 확인한 이메일이 저장된 이메일과 같아 확인 표식을 올림 - userId: {}, provider: {}", user.getId(), entry.provider());
        }
    }

    /* 같은 이메일의 통합계정에 이 소셜 계정을 잇고 로그인시킨다. 대기 정보를 만든 뒤 바뀌었을 수 있어 조건을 모두 다시 본다.
       계정 행을 잠그고 보므로, 같은 계정에 동시에 오는 연동 요청은 차례로 지나간다. 잠금을 기다리는 시간에는 제한이 있다(UserRowLock) */
    private OAuthLoginResult linkAndLogin(final PendingEntry entry, final String token, final String browserKey) {
        String userId = requireUserId(entry);
        User user = userRowLock.withWaitLimit(() -> userRepository.findByIdForUpdate(userId))
                .orElseThrow(() -> rejected(LINK_CONFIRM, entry, Reject.ACCOUNT_NOT_FOUND, AuthErrorCode.USER_NOT_FOUND));
        if (!OAuthEmailLink.isUsable(user)) {
            throw rejected(LINK_CONFIRM, entry, Reject.ACCOUNT_DISABLED, AuthErrorCode.ACCOUNT_DISABLED);
        }
        if (!entry.emailVerified()) {
            throw rejected(LINK_CONFIRM, entry, Reject.PROVIDER_EMAIL_UNVERIFIED, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        if (!OAuthEmailLink.comparable(entry.email())) {
            throw rejected(LINK_CONFIRM, entry, Reject.EMAIL_NOT_COMPARABLE, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        Reject account = OAuthEmailLink.accountRejection(user);
        if (account != null) {
            throw rejected(LINK_CONFIRM, entry, account, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        if (!OAuthEmailLink.sameEmail(entry.email(), user.getEmail())) {
            throw rejected(LINK_CONFIRM, entry, Reject.EMAIL_MISMATCH, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        /* 같은 이메일의 계정이 지금도 이 계정 하나뿐인지 다시 본다(대기 정보를 만든 뒤 같은 이메일의 계정이 더 생겼을 수 있다) */
        List<User> sameEmail = userRepository.findAllByNormalizedEmail(OAuthEmailLink.normalize(entry.email()));
        if (sameEmail.size() != 1 || !user.getId().equals(sameEmail.get(0).getId())) {
            throw rejected(LINK_CONFIRM, entry, Reject.EMAIL_NOT_UNIQUE, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        /* 대기 중에 이 소셜 계정이 다른 곳에서 먼저 가입·연동됐으면 처음부터 다시 한다(그때는 existing이 된다) */
        if (userOauthRepository.findByProviderAndProviderUid(entry.provider(), entry.providerUid()).isPresent()) {
            throw rejected(LINK_CONFIRM, entry, Reject.SOCIAL_ACCOUNT_ALREADY_LINKED, AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        /* 한 통합계정에 같은 provider의 소셜 계정은 하나만 잇는다 */
        if (userOauthRepository.existsByUserIdAndProvider(user.getId(), entry.provider())) {
            throw rejected(LINK_CONFIRM, entry, Reject.PROVIDER_ALREADY_LINKED, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        consume(token, browserKey);
        saveOauthLink(user.getId(), entry, OAuthEmailLink.normalize(entry.email()));

        /* 감사 로그: 내부 계정 id, provider, 시각만 남긴다(이메일·소셜 사용자 id는 남기지 않는다) */
        log.info("[OAuthPendingService] 감사: 소셜 계정 연동 - userId: {}, provider: {}, at: {}", user.getId(), entry.provider(), Instant.now());
        String role = userRoleResolver.resolvePrimaryRole(user.getId());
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
        InputText.checkVisible(nickname, "닉네임", NICKNAME_MAX_LENGTH);

        PendingEntry entry = requireEntry(token, browserKey);
        rejectEmailInUse(entry);
        if (!OAuthPendingStore.STATUS_NEW.equals(entry.status())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_ALREADY_LINKED);
        }
        /* 대기 중에 다른 곳에서 먼저 가입·연동됐을 수 있다 */
        if (userOauthRepository.findByProviderAndProviderUid(entry.provider(), entry.providerUid()).isPresent()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_ALREADY_LINKED);
        }
        /* 견줄 수 없는 이메일로는 가입시키지 않는다(대기 정보를 만들 때와 같은 규칙) */
        if (!OAuthEmailLink.comparable(entry.email())) {
            throw rejected(PENDING_REQUEST, entry, Reject.EMAIL_NOT_COMPARABLE, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
        String email = verifiedEmail(entry);
        if (email != null && !userRepository.findAllByNormalizedEmail(email).isEmpty()) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }

        consume(token, browserKey);

        User user = User.builder()
                .id(UlidUtils.generate())
                .nickname(nickname)
                .email(email)
                .emailVerifiedYn(email != null ? YnUtils.Y : YnUtils.N)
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

    /* 소셜 쪽이 확인했다고 알려 준 이메일만 계정과 연동에 저장한다. 계정에는 그렇게 저장했다는 표식(email_verified_yn = Y)을 함께 남긴다.
       저장하는 값은 앞뒤 공백을 떼고 소문자로 맞춘 값이다. 확인되지 않은 이메일과 이메일 칸보다 긴 이메일은 저장하지 않는다
       (auth_users.email은 NULL을 허용하고 unique는 NULL끼리 부딪히지 않는다) */
    private String verifiedEmail(final PendingEntry entry) {
        String email = OAuthEmailLink.normalize(entry.email());
        boolean usable = entry.emailVerified() && !email.isEmpty() && !OAuthEmailLink.tooLong(email);
        return usable ? email : null;
    }

    /* 위에서 같은 이메일이 없는 것을 보았어도, 같은 이메일(대소문자만 다른 이메일 포함)의 가입이 동시에 오면 unique 제약에서 하나가 막힌다.
       바로 flush해서 여기서 잡고, 이미 가입된 이메일일 때와 같은 응답으로 바꾼다. 예외 문구에는 이메일이 들어 있어 로그에 남기지 않는다 */
    private void insertUser(final User user) {
        try {
            userRepository.saveAndFlush(user);
        } catch (DataIntegrityViolationException e) {
            String constraint = violatedConstraint(e);
            if (user.getEmail() != null && (EMAIL_UNIQUE_CONSTRAINT.equalsIgnoreCase(constraint)
                    || EMAIL_LOWER_UNIQUE_INDEX.equalsIgnoreCase(constraint))) {
                log.info("[OAuthPendingService] 같은 이메일의 가입이 먼저 끝나 가입을 거절 - provider: {}", user.getAuthProvider());
                throw new ZemnnniException(AuthErrorCode.OAUTH_EMAIL_IN_USE);
            }
            throw e;
        }
    }

    /* 걸린 제약의 이름. 제약 위반이 아니거나 이름을 알 수 없으면 null */
    private String violatedConstraint(final DataIntegrityViolationException e) {
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            if (cause instanceof ConstraintViolationException violation && violation.getConstraintName() != null) {
                return violation.getConstraintName();
            }
        }
        return null;
    }

    /* 위에서 이 소셜 계정이 이어져 있지 않은 것을 보았어도, 같은 소셜 계정의 가입·연동이 동시에 오면 (provider, provider_uid) unique 제약에서 하나가 막힌다.
       바로 flush해서 여기서 잡고 409로 바꾼다(트랜잭션은 되돌려져 계정도 남지 않는다). 예외 문구에는 소셜 쪽 사용자 id가 들어 있어 로그에 남기지 않는다 */
    private void saveOauthLink(final String userId, final PendingEntry entry, final String email) {
        try {
            userOauthRepository.saveAndFlush(UserOauth.builder()
                    .id(UlidUtils.generate())
                    .userId(userId)
                    .provider(entry.provider())
                    .providerUid(entry.providerUid())
                    .email(email)
                    .createdAt(LocalDateTime.now())
                    .build());
        } catch (DataIntegrityViolationException e) {
            if (OAUTH_UID_UNIQUE_CONSTRAINT.equalsIgnoreCase(violatedConstraint(e))) {
                log.info("[OAuthPendingService] 같은 소셜 계정의 가입·연동이 먼저 끝나 거절 - provider: {}", entry.provider());
                throw new ZemnnniException(AuthErrorCode.OAUTH_ACCOUNT_IN_USE);
            }
            throw e;
        }
    }

    /* 토큰이 없거나, 만료됐거나, 이 브라우저의 것이 아니면 모두 같은 응답이다 */
    private PendingEntry requireEntry(final String token, final String browserKey) {
        PendingEntry entry = pendingStore.get(token, browserKey);
        if (entry == null || isBlank(entry.provider()) || isBlank(entry.providerUid())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        return entry;
    }

    /* 계정 id가 빈 대기 정보로는 계정을 찾지 않는다 */
    private String requireUserId(final PendingEntry entry) {
        if (isBlank(entry.userId())) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
        return entry.userId();
    }

    private static boolean isBlank(final String value) {
        return value == null || value.isBlank();
    }

    /* 찾고 지우기를 한 번에 한다. 같은 토큰의 동시 요청 가운데 하나만 여기를 지난다 */
    private void consume(final String token, final String browserKey) {
        if (pendingStore.consume(token, browserKey) == null) {
            throw new ZemnnniException(AuthErrorCode.OAUTH_SESSION_EXPIRED);
        }
    }

    /* 같은 이메일의 통합계정이 있는데 이 소셜 계정은 거기에 이어져 있지 않다. 로그인도 연동도 가입도 하지 않는다.
       이 대기 정보에는 대상 계정이 없다. 어느 계정 때문인지와 까닭은 대기 정보를 만들 때(CustomOAuth2UserService) 남긴다 */
    private void rejectEmailInUse(final PendingEntry entry) {
        if (OAuthPendingStore.STATUS_EMAIL_IN_USE.equals(entry.status())) {
            throw rejected(PENDING_REQUEST, entry, Reject.EMAIL_IN_USE, AuthErrorCode.OAUTH_EMAIL_IN_USE);
        }
    }

    /* 거절을 로그에 남기고 던질 예외를 만든다. 대상 계정의 내부 id, provider, 까닭 코드만 남긴다(이메일·소셜 사용자 id·토큰은 남기지 않는다).
       대상 계정이 없는 대기 정보면 id 자리는 "-"다 */
    private ZemnnniException rejected(final String what, final PendingEntry entry, final Reject reason, final AuthErrorCode code) {
        log.info("[OAuthPendingService] {} 거절 - userId: {}, provider: {}, reason: {}",
                what, isBlank(entry.userId()) ? "-" : entry.userId(), entry.provider(), reason);
        return new ZemnnniException(code);
    }
}
