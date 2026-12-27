/* ==========================================================================
   [myworld-auth] 사용자 인증 처리 비즈니스 로직 클래스 (AuthService.java)
   ========================================================================== */

package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.support.RefreshTokenReusedException;
import com.zemnnni.auth.domain.auth.dto.LoginRequest;
import com.zemnnni.auth.domain.auth.dto.LoginResponse;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.PasswordMatcher;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayDeque;
import java.util.Deque;


/**
 * [AuthService] 사용자 로그인 및 토큰 발급 처리를 집행하는 비즈니스 서비스 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class AuthService {

    private final UserRepository userRepository;
    private final UserPreferenceRepository userPreferenceRepository;
    private final PasswordEncoder passwordEncoder;
    private final LogoutTimeRecorder logoutTimeRecorder;
    private final RefreshTokenService refreshTokenService;
    private final UserRoleResolver userRoleResolver;
    private final LoginAttemptLimiter loginAttemptLimiter;
    private final UserRowLock userRowLock;
    private volatile String placeholderPassword;

    /* 로그아웃 요청 하나가 사용자 행 잠금을 얻으려는 횟수(합쳐서 센다), 한 번에 기다리는 시간, 시도 사이에 쉬는 시간. 다 합쳐 15초 안이다 */
    static final int LOGOUT_ATTEMPTS = 3;
    static final long LOGOUT_LOCK_WAIT_LIMIT_MS = 4000;
    static final long LOGOUT_RETRY_PAUSE_MS = 500;
    long logoutRetryPauseMs = LOGOUT_RETRY_PAUSE_MS;

    /* 수동 생성자 주입 표준 */
    public AuthService(UserRepository userRepository, UserPreferenceRepository userPreferenceRepository,
                        PasswordEncoder passwordEncoder, LogoutTimeRecorder logoutTimeRecorder,
                        RefreshTokenService refreshTokenService, UserRoleResolver userRoleResolver,
                        LoginAttemptLimiter loginAttemptLimiter, UserRowLock userRowLock) {
        this.userRepository = userRepository;
        this.userPreferenceRepository = userPreferenceRepository;
        this.passwordEncoder = passwordEncoder;
        this.logoutTimeRecorder = logoutTimeRecorder;
        this.refreshTokenService = refreshTokenService;
        this.userRoleResolver = userRoleResolver;
        this.loginAttemptLimiter = loginAttemptLimiter;
        this.userRowLock = userRowLock;
    }

    /* 계정의 비밀번호 대신 견줄 값. 어느 계정의 것도 아니고 실행 때 만든다 */
    @PostConstruct
    void preparePlaceholderPassword() {
        placeholderPassword();
    }

    private String placeholderPassword() {
        String value = placeholderPassword;
        if (value == null) {
            value = passwordEncoder.encode(UlidUtils.generate() + UlidUtils.generate());
            placeholderPassword = value;
        }
        return value;
    }

    /* 액세스 토큰(JSON 응답 바디)과 리프레시 토큰(HttpOnly 쿠키용 원문)을 함께 반환하기 위한 내부 전달용 -
       LoginResponse 자체(프론트 계약)에는 리프레시 토큰을 절대 담지 않는다 */
    public record AuthTokens(LoginResponse response, String refreshToken) {}

    /**
     * 사용자 로그인 인증 정보 검증 후 유효한 서명 JWT 토큰을 발행합니다.
     *
     * @param request 로그인 자격 증명 DTO (아이디, 패스워드)
     * @return 발급 완료된 AccessToken 및 사용자 정보 DTO
     */
    @Transactional
    public AuthTokens login(final LoginRequest request) {
        /* 0. 쓸 수 없는 값의 요청은 조회 전에 거절 */
        if (request == null || request.hasUnusableField()) {
            throw new ZemnnniException(AuthErrorCode.LOGIN_FAILED);
        }
        log.debug("[AuthService] 로그인 인증 프로세스 수신 - ID: {}", request.getLoginId());

        /* 1~2. 회원을 찾고 비밀번호를 견준다. 한 아이디로 잇달아 틀렸으면 찾지도 견주지도 않고 거절한다 */
        final String userId = authenticate(request).getId();

        /* 비밀번호를 견준 뒤에 사용자 행을 잠그고, 잠근 뒤의 값으로 이어 간다. 탈퇴한 회원은 없는 아이디와 같게 답한다 */
        final User user = userRowLock.lockActiveUser(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.LOGIN_FAILED));

        /* 3. 회원 활성 사용여부 검증 (useYn VARCHAR(1) 'Y'/'N' 표준 규격) */
        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw new ZemnnniException(AuthErrorCode.ACCOUNT_LOCKED);
        }

        /* 4. 유저 권한 정보 조회 */
        final String roleName = userRoleResolver.resolvePrimaryRole(user.getId());

        /* 5. 공통 JwtUtils 활용 서명 토큰 발행 */
        final String accessToken = JwtUtils.generateToken(user.getId(), roleName);

        /* 6. 장수명 리프레시 토큰 발급 - HttpOnly 쿠키로만 전달, 응답 바디에는 절대 안 담음 */
        final String refreshToken = refreshTokenService.issue(user.getId());

        log.info("[AuthService] 사용자 인증 성공 및 JWT 토큰 발행 완료 - ID: {}, Role: {}", user.getId(), roleName);

        final UserDetailResponse userDetail = UserDetailResponse.of(user, roleName);

        /* 7. 사용자 글로벌 개인화 설정 조회 */
        final UserPreference pref = userPreferenceRepository.findByUserId(user.getId())
                .orElse(null);
        final UserPreferenceResponse prefResponse = UserPreferenceResponse.of(pref);

        return new AuthTokens(new LoginResponse(accessToken, userDetail, prefResponse), refreshToken);
    }

    private User authenticate(final LoginRequest request) {
        try (LoginAttemptLimiter.Attempt attempt = loginAttemptLimiter.begin(request.getLoginId())) {
            final User user = findLoginUser(request.getLoginId());

            /* 단방향 암호화 매칭 검증 (DelegatingPasswordEncoder). 견줄 비밀번호가 없는 요청도 견주기는 하고 로그인 실패로 답한다 */
            final boolean hasPassword = user != null && PasswordMatcher.hasPassword(user.getPassword());
            final boolean matched = PasswordMatcher.matches(passwordEncoder, request.getPassword(),
                    hasPassword ? user.getPassword() : placeholderPassword());
            if (!hasPassword || !matched) {
                attempt.failed(user == null ? null : user.getId());
                throw new ZemnnniException(AuthErrorCode.LOGIN_FAILED);
            }
            attempt.succeeded(user.getId());
            return user;
        }
    }

    /* 받은 아이디 그대로 먼저 찾고, 없을 때만 소문자로 바꾼 값으로 한 번 더 찾는다. 새 아이디는 소문자로 저장되기 때문이다.
       새 아이디의 규칙은 보지 않는다. 전에 만든 아이디는 그대로 로그인한다 */
    private User findLoginUser(final String loginId) {
        final User exact = userRepository.findByLoginId(loginId).orElse(null);
        final String lowered = InputText.lowerCaseAscii(loginId);
        if (exact != null || lowered.equals(loginId)) {
            return exact;
        }
        return userRepository.findByLoginId(lowered).orElse(null);
    }

    /**
     * 리프레시 토큰 쿠키가 유효할 때 새 액세스 토큰 + 로테이션된 리프레시 토큰을 발급합니다
     * (SSO 무한 리다이렉트 방지 + 세션 연장용). 예전에는 액세스 토큰 자체를 복사한 1시간짜리
     * 쿠키로 이 역할을 했는데, 그러면 결국 1시간마다 재로그인이 필요해서 별도의 장수명
     * 리프레시 토큰(기본 30일, admin-ui에서 조정 가능)으로 대체함.
     *
     * @param rawRefreshToken 쿠키에서 추출한 리프레시 토큰 원문
     * @return 갱신된 AuthTokens
     */
    @Transactional(noRollbackFor = RefreshTokenReusedException.class)
    public AuthTokens refresh(final String rawRefreshToken) {
        final RefreshTokenService.RotationResult rotation = refreshTokenService.rotate(rawRefreshToken);

        final User user = userRepository.findById(rotation.userId())
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.SESSION_INVALID));

        if (!YnUtils.Y.equals(user.getUseYn())) {
            throw new ZemnnniException(AuthErrorCode.ACCOUNT_LOCKED);
        }

        final String roleName = userRoleResolver.resolvePrimaryRole(user.getId());
        final String accessToken = JwtUtils.generateToken(user.getId(), roleName);

        final UserDetailResponse userDetail = UserDetailResponse.of(user, roleName);
        final UserPreference pref = userPreferenceRepository.findByUserId(user.getId()).orElse(null);
        final UserPreferenceResponse prefResponse = UserPreferenceResponse.of(pref);

        log.info("[AuthService] 리프레시 토큰으로 세션 갱신 완료 - userId: {}", user.getId());
        return new AuthTokens(new LoginResponse(accessToken, userDetail, prefResponse), rotation.rawToken());
    }

    /**
     * 리프레시 토큰을 전부 끊고 로그아웃 시각을 Redis에 기록해, 해당 사용자에게 발급된 모든 서비스의 JWT를 즉시 무효화합니다.
     * 게이트웨이는 매 요청마다 이 시각과 토큰 발급시각(iat)을 비교해, 로그아웃 이전에 발급된
     * 토큰이면 만료 전이라도 거부합니다.
     *
     * 로그아웃은 이 브라우저의 로그인을 모두 끝낸다. 리프레시 토큰은 살아 있는 것만 받는다. 끊긴 토큰, 만료된 토큰, 모르는 값으로는 아무것도 바꾸지 않는다.
     *
     * @param gatewayUserId    게이트웨이가 Bearer JWT를 검증하고 넣어 준 X-User-Id (토큰이 없거나 무효면 null).
     *                         auth는 JWT를 직접 검증하지 않는다 - 검증은 게이트웨이만 한다.
     * @param rawRefreshToken  쿠키에서 추출한 리프레시 토큰 원문 (없으면 null)
     */
    @Transactional(propagation = Propagation.NOT_SUPPORTED)
    public void logout(final String gatewayUserId, final String rawRefreshToken) {
        final String markedUserId = gatewayUserId == null || gatewayUserId.isBlank() ? null : gatewayUserId;

        /* 로그아웃 시각은 리프레시 토큰을 끊은 트랜잭션 안에서 커밋 전에 적는다. 끊지 못하면 적지 않고, 적지 못하면 끊은 것도 되돌려진다.
           사용자마다 트랜잭션을 나눈다 */
        final Deque<LogoutStep> remaining = new ArrayDeque<>();
        refreshTokenService.findLiveOwner(rawRefreshToken)
                .filter(owner -> !owner.userId().equals(markedUserId))
                .ifPresent(owner -> remaining.add(new LogoutStep(owner.userId(), () -> refreshTokenService.revokeAllForOwner(
                        owner, LOGOUT_LOCK_WAIT_LIMIT_MS, () -> recordLogoutTime(owner.userId())))));
        if (markedUserId != null) {
            remaining.add(new LogoutStep(markedUserId, () -> refreshTokenService.revokeAllForUser(
                    markedUserId, LOGOUT_LOCK_WAIT_LIMIT_MS, () -> recordLogoutTime(markedUserId))));
        }
        runWithinAttempts(remaining);
    }

    /* 로그아웃할 사용자 하나와 그 사용자의 토큰을 끊는 일(트랜잭션 하나) */
    private record LogoutStep(String userId, Runnable revoke) {}

    /* 사용자 행 잠금을 제한 시간 안에 얻지 못하면 시도마다 새 트랜잭션으로 다시 하고, 사이에는 잠금도 커넥션도 쥐지 않는다.
       시도 횟수는 일마다가 아니라 합쳐서 세고, 다 쓰고도 남은 일이 있으면 마지막 잠금 실패로 끝낸다 */
    private void runWithinAttempts(final Deque<LogoutStep> remaining) {
        UserRowLockTimeoutException lastTimeout = null;
        for (int attempt = 1; !remaining.isEmpty(); attempt++) {
            if (attempt > LOGOUT_ATTEMPTS) {
                throw lastTimeout;
            }
            final LogoutStep step = remaining.peek();
            try {
                step.revoke().run();
                remaining.remove();
            } catch (UserRowLockTimeoutException e) {
                lastTimeout = e;
                if (attempt >= LOGOUT_ATTEMPTS || !pauseBeforeRetry()) {
                    throw e;
                }
                log.debug("[AuthService] 로그아웃 다시 시도 - userId: {}", step.userId());
            }
        }
    }

    /* 제한 시간 안에 적지 못하면 예외로 끝나 리프레시 토큰을 끊은 트랜잭션이 되돌려진다 */
    private void recordLogoutTime(final String userId) {
        logoutTimeRecorder.record(userId);
        log.info("[AuthService] 통합 로그아웃 처리 완료 - 전 서비스 토큰 무효화 등록 - userId: {}", userId);
    }

    /* 스레드가 중단되면 더 시도하지 않는다 */
    private boolean pauseBeforeRetry() {
        try {
            Thread.sleep(logoutRetryPauseMs);
            return true;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return false;
        }
    }
}
