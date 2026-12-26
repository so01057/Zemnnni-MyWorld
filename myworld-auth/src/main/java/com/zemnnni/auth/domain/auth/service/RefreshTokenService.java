/**
 * @작성자 : jaemin.shin
 * @파일명 : RefreshTokenService
 * @작성일 : 2026-07-31
 * @설명 : 장수명 리프레시 토큰 발급/로테이션/무효화. 원문은 저장하지 않고 SHA-256 해시만 DB에 둔다.
 *
 * 로테이션: 쓸 때마다 새 토큰으로 교체하고 이전 토큰은 revoked 처리하며 바뀐 시각(rotatedDt)을 남긴다.
 *
 * 끊긴 토큰이 다시 들어왔을 때:
 *  - 갱신으로 바뀐 지 REUSE_GRACE_PERIOD_SECONDS 이내: plan/invest/portfolio/admin 앱이 같은 SSO 쿠키를 공유해
 *    거의 동시에 /silent를 부른 것으로 보고 새 토큰을 내준다.
 *  - 갱신으로 바뀐 지 유예가 지남: 재사용으로 보고 그 사용자의 모든 리프레시 토큰을 무효화한다.
 *  - 갱신이 아닌 까닭(로그아웃, 전체 끊기)으로 끊김: 유예 없이 거절하고, 다른 토큰은 건드리지 않는다.
 *
 * 한 사용자의 갱신과 전체 끊기는 그 사용자 행을 잠가 차례로 처리한다. 전체 끊기가 끝나면 그 전에 나간 토큰은 모두 끊겨 있다.
 * 재사용을 감지해 끊는 것도 갱신과 같은 트랜잭션에서 하고, 그 예외(RefreshTokenReusedException)는 트랜잭션을 되돌리지 않아 끊은 것이 커밋된다.
 * 요청 하나는 어느 길에서든 커넥션을 하나만 쓴다. 이미 끊겨 더 바뀔 것이 없는 토큰은 잠그지 않고 거절한다.
 * 사용자 행 잠금은 UserRowLock으로 얻는다. 기다리는 시간에 제한이 있고 넘기면 503으로 답한다.
 */
package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.auth.support.RefreshTokenReusedException;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.Clock;
import java.time.LocalDateTime;
import java.util.Base64;
import java.util.List;
import java.util.Optional;

@Slf4j
@Service
@Transactional(readOnly = true)
public class RefreshTokenService {

    /* 동시에 여러 앱이 같은 리프레시 토큰으로 로테이션을 시도하는 정상적인 경합을
       재사용과 구분하기 위한 유예 시간. 갱신으로 바뀐 토큰에만 준다 */
    private static final long REUSE_GRACE_PERIOD_SECONDS = 30;
    /* 리프레시 토큰 절대 수명: 로테이션으로 계속 연장해도 최초 로그인 후 이 기간이 지나면 다시 로그인해야 한다.
       관리자가 고르는 만료일(refresh.token.expiry.days)의 상한도 이 값이다 */
    public static final int ABSOLUTE_MAX_DAYS = 90;
    private static final SecureRandom SECURE_RANDOM = new SecureRandom();

    private final RefreshTokenRepository refreshTokenRepository;
    private final SystemSettingService settingService;
    private final Clock clock;
    private final UserRowLock userRowLock;

    public RefreshTokenService(RefreshTokenRepository refreshTokenRepository, SystemSettingService settingService, Clock clock,
                               UserRowLock userRowLock) {
        this.refreshTokenRepository = refreshTokenRepository;
        this.settingService = settingService;
        this.clock = clock;
        this.userRowLock = userRowLock;
    }

    public record RotationResult(String userId, String rawToken) {}

    /* 살아 있는 토큰의 주인. checkedAt은 살아 있다고 본 시각이고, 잠근 뒤 다시 볼 때도 이 시각을 기준으로 한다 */
    public record LiveTokenOwner(String userId, String tokenHash, LocalDateTime checkedAt) {}

    /* 토큰을 지금 갱신에 쓰면 어떻게 되는지. LIVE만 새 토큰을 받는다 */
    private enum TokenStatus { LIVE, EXPIRED, REVOKED, REUSED }

    private record IssuedToken(RefreshToken entity, String rawToken) {}

    /**
     * 로그인 성공 시 새 리프레시 토큰을 발급합니다.
     */
    @Transactional
    public String issue(final String userId) {
        return createToken(userId, LocalDateTime.now(clock).plusDays(ABSOLUTE_MAX_DAYS)).rawToken();
    }

    /**
     * 리프레시 토큰 쿠키를 검증하고, 유효하면 로테이션(이전 토큰 폐기 + 새 토큰 발급)합니다.
     *
     * @param rawToken 쿠키에서 추출한 원문 리프레시 토큰
     * @return 사용자 ID와 새로 발급된 원문 토큰
     * @throws ZemnnniException 토큰이 없거나, 만료됐거나, 끊긴 경우
     * @throws RefreshTokenReusedException 재사용으로 판단된 경우. 이 예외는 트랜잭션을 되돌리지 않는다
     *         (이 메서드를 트랜잭션 안에서 부르는 쪽도 같은 noRollbackFor를 둔다)
     */
    @Transactional(noRollbackFor = RefreshTokenReusedException.class)
    public RotationResult rotate(final String rawToken) {
        if (rawToken == null || rawToken.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.REFRESH_COOKIE_MISSING);
        }

        /* 사용자 행을 먼저 잠그고 토큰을 읽는다. 같은 사용자의 갱신·전체 끊기가 끝난 뒤의 상태를 보게 된다.
           이미 끊겨 더 바뀔 것이 없는 토큰은 잠그지 않고 읽기만 한다 */
        final String tokenHash = sha256(rawToken);
        final LocalDateTime now = LocalDateTime.now(clock);
        final boolean locked = !isSettled(tokenHash, now);
        if (locked) {
            userRowLock.lockUserByTokenHash(tokenHash);
        }
        final RefreshToken token = refreshTokenRepository.findByTokenHash(tokenHash)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.SESSION_INVALID));

        final LocalDateTime absoluteExpiresDt = absoluteExpiry(token.getAbsoluteExpiresDt(), token.getCreateDt(), now);
        final TokenStatus status = statusOf(token.getExpiresDt(), absoluteExpiresDt, token.getRevokedYn(), token.getRotatedDt(), now);
        if (status == TokenStatus.EXPIRED) {
            throw new ZemnnniException(AuthErrorCode.SESSION_EXPIRED);
        }
        if (status == TokenStatus.REVOKED) {
            log.debug("[RefreshTokenService] 로그아웃·전체 끊기로 끊긴 토큰 - 거절. userId: {}", token.getUserId());
            throw new ZemnnniException(AuthErrorCode.SESSION_INVALID);
        }
        if (status == TokenStatus.REUSED) {
            revokeAfterReuse(token.getUserId(), locked);
            throw new RefreshTokenReusedException();
        }
        if (YnUtils.isY(token.getRevokedYn())) {
            log.debug("[RefreshTokenService] 유예 기간 내 재사용 - 다른 앱과의 동시 갱신으로 판단, 정상 처리. userId: {}", token.getUserId());
        }

        final IssuedToken next = createToken(token.getUserId(), absoluteExpiresDt);
        if (!YnUtils.isY(token.getRevokedYn())) {
            token.setRevokedYn(YnUtils.Y);
            token.setReplacedById(next.entity().getId());
            token.setRotatedDt(now);
            refreshTokenRepository.save(token);
        }
        return new RotationResult(token.getUserId(), next.rawToken());
    }

    /**
     * 로그아웃 시 해당 사용자의 살아있는 리프레시 토큰을 전부 무효화합니다
     * (기존 Redis 로그아웃 마커와 동일하게 "전체 기기 로그아웃" 철학을 따름).
     * 방금 갱신으로 바뀌어 유예 중인 토큰도 유예를 끝낸다(rotatedDt를 비워 갱신이 아닌 까닭으로 끊긴 토큰과 같게 둔다).
     * 같은 사용자의 갱신과 겹치면 사용자 행 잠금으로 차례를 기다리므로, 끝난 뒤에는 그 갱신이 내준 토큰도 끊겨 있다.
     */
    @Transactional
    public void revokeAllForUser(final String userId) {
        userRowLock.lockUser(userId);
        revokeAll(userId);
    }

    /**
     * 위와 같은 전체 끊기를 잠금 대기 제한을 정해서 하고, 끊은 것을 DB에 보낸 뒤 커밋 전에 afterRevoked를 돌린다.
     * 잠금을 얻지 못했거나 afterRevoked가 실패하면 트랜잭션이 되돌려져 끊긴 토큰이 없다.
     */
    @Transactional
    public void revokeAllForUser(final String userId, final long lockWaitLimitMs, final Runnable afterRevoked) {
        userRowLock.lockUser(userId, lockWaitLimitMs);
        revokeAll(userId);
        refreshTokenRepository.flush();
        afterRevoked.run();
    }

    /**
     * 살아 있는 토큰의 주인에게 위와 같은 전체 끊기를 한다. 사용자 행을 잠근 뒤 그 토큰을 다시 보고,
     * 그사이 끊겼으면 아무것도 바꾸지 않고 afterRevoked도 돌리지 않는다.
     */
    @Transactional
    public void revokeAllForOwner(final LiveTokenOwner owner, final long lockWaitLimitMs, final Runnable afterRevoked) {
        userRowLock.lockUser(owner.userId(), lockWaitLimitMs);
        if (findLiveState(owner.tokenHash(), owner.checkedAt()).isEmpty()) {
            return;
        }
        revokeAll(owner.userId());
        refreshTokenRepository.flush();
        afterRevoked.run();
    }

    /* 끊긴 토큰 가운데 다시 들어와도 바꿀 것이 없는 것: 갱신이 아닌 까닭으로 끊겼거나,
       갱신으로 바뀐 지 유예가 지났고 그 사용자에게 살아 있는 토큰이 없다. 토큰 행을 영속성 컨텍스트에 올리지 않고 본다 */
    private boolean isSettled(final String tokenHash, final LocalDateTime now) {
        final RefreshTokenRepository.TokenState state = refreshTokenRepository.findStateByTokenHash(tokenHash).orElse(null);
        if (state == null || !YnUtils.isY(state.getRevokedYn())) {
            return false;
        }
        if (state.getRotatedDt() == null) {
            return true;
        }
        return !state.getRotatedDt().isAfter(graceCutoff(now))
                && !refreshTokenRepository.existsByUserIdAndRevokedYn(state.getUserId(), YnUtils.N);
    }

    /* 재사용 감지 때의 전체 끊기. 갱신과 같은 트랜잭션, 같은 커넥션에서 한다. 살아 있는 토큰이 없으면 아무것도 쓰지 않는다 */
    private void revokeAfterReuse(final String userId, final boolean locked) {
        if (!locked) {
            if (!refreshTokenRepository.existsByUserIdAndRevokedYn(userId, YnUtils.N)) {
                log.debug("[RefreshTokenService] 폐기된 리프레시 토큰 재사용 - 이미 전체 무효화됨. userId: {}", userId);
                return;
            }
            userRowLock.lockUser(userId);
        }
        revokeAll(userId);
        log.warn("[RefreshTokenService] 폐기된 리프레시 토큰 재사용 감지 - 전체 무효화. userId: {}", userId);
    }

    /* 사용자 행 잠금을 이미 쥔 쪽에서 부른다 */
    private void revokeAll(final String userId) {
        final List<RefreshToken> active = refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N);
        for (RefreshToken token : active) {
            token.setRevokedYn(YnUtils.Y);
        }
        refreshTokenRepository.saveAll(active);

        final List<RefreshToken> inGrace = refreshTokenRepository
                .findAllByUserIdAndRotatedDtAfter(userId, graceCutoff(LocalDateTime.now(clock)));
        for (RefreshToken token : inGrace) {
            token.setRotatedDt(null);
        }
        refreshTokenRepository.saveAll(inGrace);
    }

    private static LocalDateTime graceCutoff(final LocalDateTime now) {
        return now.minusSeconds(REUSE_GRACE_PERIOD_SECONDS);
    }

    /* 절대 수명: 컬럼 추가 전 발급분은 발급일 기준으로 계산 */
    private static LocalDateTime absoluteExpiry(final LocalDateTime absoluteExpiresDt, final LocalDateTime createDt,
                                                final LocalDateTime now) {
        return absoluteExpiresDt != null ? absoluteExpiresDt : (createDt != null ? createDt : now).plusDays(ABSOLUTE_MAX_DAYS);
    }

    /**
     * 로그아웃이 리프레시 토큰 쿠키로 사용자를 찾을 때 쓴다. 살아 있는 토큰(지금 갱신에 쓰면 새 토큰을 받는 것)의 주인만 돌려준다.
     * 끊긴 토큰, 만료된 토큰, 모르는 값이면 비어 있고, 아무것도 바꾸지 않는다.
     */
    public Optional<LiveTokenOwner> findLiveOwner(final String rawToken) {
        if (rawToken == null || rawToken.isBlank()) {
            return Optional.empty();
        }
        final String tokenHash = sha256(rawToken);
        final LocalDateTime now = LocalDateTime.now(clock);
        return findLiveState(tokenHash, now).map(state -> new LiveTokenOwner(state.getUserId(), tokenHash, now));
    }

    private Optional<RefreshTokenRepository.TokenState> findLiveState(final String tokenHash, final LocalDateTime now) {
        return refreshTokenRepository.findStateByTokenHash(tokenHash)
                .filter(state -> statusOf(state.getExpiresDt(),
                        absoluteExpiry(state.getAbsoluteExpiresDt(), state.getCreateDt(), now),
                        state.getRevokedYn(), state.getRotatedDt(), now) == TokenStatus.LIVE);
    }

    /* 갱신(rotate)과 로그아웃(findLiveOwner)이 함께 쓰는 판정. 갱신으로 바뀐 토큰은 유예 안이면 살아 있는 것으로 본다 */
    private static TokenStatus statusOf(final LocalDateTime expiresDt, final LocalDateTime absoluteExpiresDt,
                                        final String revokedYn, final LocalDateTime rotatedDt, final LocalDateTime now) {
        if (expiresDt.isBefore(now) || absoluteExpiresDt.isBefore(now)) {
            return TokenStatus.EXPIRED;
        }
        if (!YnUtils.isY(revokedYn)) {
            return TokenStatus.LIVE;
        }
        if (rotatedDt == null) {
            return TokenStatus.REVOKED;
        }
        return rotatedDt.isAfter(graceCutoff(now)) ? TokenStatus.LIVE : TokenStatus.REUSED;
    }

    /* 새 토큰의 만료는 (지금 + 설정 일수)와 절대 만료 중 이른 쪽 */
    private IssuedToken createToken(final String userId, final LocalDateTime absoluteExpiresDt) {
        final String raw = generateRawToken();
        final int days = getExpiryDays();
        final LocalDateTime slidingExpiresDt = LocalDateTime.now(clock).plusDays(days);

        final RefreshToken entity = RefreshToken.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .tokenHash(sha256(raw))
                .expiresDt(slidingExpiresDt.isBefore(absoluteExpiresDt) ? slidingExpiresDt : absoluteExpiresDt)
                .absoluteExpiresDt(absoluteExpiresDt)
                .revokedYn(YnUtils.N)
                .build();
        refreshTokenRepository.save(entity);
        return new IssuedToken(entity, raw);
    }

    /* admin-ui에서 고른 만료일. 쿠키 Max-Age도 이 값을 쓴다. 상한 도입 전에 저장된 큰 값이 남아 있어도
       토큰보다 오래 사는 쿠키가 생기지 않도록 절대 수명으로 자른다 */
    public int getExpiryDays() {
        return Math.min(settingService.getInt(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, 30), ABSOLUTE_MAX_DAYS);
    }

    private static String generateRawToken() {
        final byte[] bytes = new byte[32]; /* 256비트 - 브루트포스 불가능한 엔트로피 */
        SECURE_RANDOM.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    private static String sha256(final String value) {
        try {
            final MessageDigest digest = MessageDigest.getInstance("SHA-256");
            final byte[] hash = digest.digest(value.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            final StringBuilder sb = new StringBuilder(hash.length * 2);
            for (byte b : hash) sb.append(String.format("%02x", b));
            return sb.toString();
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 알고리즘을 사용할 수 없습니다.", e);
        }
    }
}
