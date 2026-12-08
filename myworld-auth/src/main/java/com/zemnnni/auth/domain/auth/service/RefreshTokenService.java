/**
 * @작성자 : jaemin.shin
 * @파일명 : RefreshTokenService
 * @작성일 : 2026-07-31
 * @설명 : 장수명 리프레시 토큰 발급/로테이션/무효화. 원문은 저장하지 않고 SHA-256 해시만 DB에 둔다.
 *
 * 로테이션: 쓸 때마다 새 토큰으로 교체하고 이전 토큰은 revoked 처리. 이미 revoked된 토큰이
 * 다시 들어오면 도난 후 재사용 시도로 간주해 그 사용자의 모든 리프레시 토큰을 무효화한다.
 *
 * 다만 이 서비스는 plan/invest/portfolio/admin 4개 앱이 같은 SSO 쿠키를 공유하는 구조라,
 * 사용자가 여러 앱을 거의 동시에 열면(각 앱이 독립적으로 /silent를 호출) 같은 리프레시 토큰으로
 * 정상적인 동시 로테이션 요청이 경합할 수 있다 - 이걸 도난으로 오탐하면 정상 사용자가 전체
 * 로그아웃당하는 억울한 상황이 생긴다. 그래서 방금(REUSE_GRACE_PERIOD_SECONDS 이내) 로테이션된
 * 토큰의 재사용은 눈감아주고, 그 유예 기간이 지난 뒤의 재사용만 진짜 도난으로 취급한다.
 */
package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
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
       도난 재사용과 구분하기 위한 유예 시간 */
    private static final long REUSE_GRACE_PERIOD_SECONDS = 30;
    /* 리프레시 토큰 절대 수명: 로테이션으로 계속 연장해도 최초 로그인 후 이 기간이 지나면 다시 로그인해야 한다.
       관리자가 고르는 만료일(refresh.token.expiry.days)의 상한도 이 값이다 */
    public static final int ABSOLUTE_MAX_DAYS = 90;
    private static final SecureRandom SECURE_RANDOM = new SecureRandom();

    private final RefreshTokenRepository refreshTokenRepository;
    private final SystemSettingService settingService;
    private final Clock clock;

    public RefreshTokenService(RefreshTokenRepository refreshTokenRepository, SystemSettingService settingService, Clock clock) {
        this.refreshTokenRepository = refreshTokenRepository;
        this.settingService = settingService;
        this.clock = clock;
    }

    public record RotationResult(String userId, String rawToken) {}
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
     * @throws IllegalStateException 토큰이 없거나, 만료됐거나, 도난 재사용으로 판단된 경우
     */
    @Transactional
    public RotationResult rotate(final String rawToken) {
        if (rawToken == null || rawToken.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.REFRESH_COOKIE_MISSING);
        }

        final RefreshToken token = refreshTokenRepository.findByTokenHash(sha256(rawToken))
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.SESSION_INVALID));

        final LocalDateTime now = LocalDateTime.now(clock);
        if (token.getExpiresDt().isBefore(now)) {
            throw new ZemnnniException(AuthErrorCode.SESSION_EXPIRED);
        }
        /* 절대 수명: 컬럼 추가 전 발급분은 발급일 기준으로 계산 */
        final LocalDateTime absoluteExpiresDt = token.getAbsoluteExpiresDt() != null
                ? token.getAbsoluteExpiresDt()
                : (token.getCreateDt() != null ? token.getCreateDt() : now).plusDays(ABSOLUTE_MAX_DAYS);
        if (absoluteExpiresDt.isBefore(now)) {
            throw new ZemnnniException(AuthErrorCode.SESSION_EXPIRED);
        }

        if (YnUtils.isY(token.getRevokedYn())) {
            final boolean withinGrace = token.getModifyDt() != null
                    && token.getModifyDt().isAfter(LocalDateTime.now(clock).minusSeconds(REUSE_GRACE_PERIOD_SECONDS));
            if (!withinGrace) {
                revokeAllForUser(token.getUserId());
                log.warn("[RefreshTokenService] 폐기된 리프레시 토큰 재사용 감지 - 전체 무효화. userId: {}", token.getUserId());
                throw new ZemnnniException(AuthErrorCode.REFRESH_TOKEN_REUSED);
            }
            log.debug("[RefreshTokenService] 유예 기간 내 재사용 - 다른 앱과의 동시 갱신으로 판단, 정상 처리. userId: {}", token.getUserId());
        }

        final IssuedToken next = createToken(token.getUserId(), absoluteExpiresDt);
        if (!YnUtils.isY(token.getRevokedYn())) {
            token.setRevokedYn(YnUtils.Y);
            token.setReplacedById(next.entity().getId());
            refreshTokenRepository.save(token);
        }
        return new RotationResult(token.getUserId(), next.rawToken());
    }

    /**
     * 로그아웃 시 해당 사용자의 살아있는 리프레시 토큰을 전부 무효화합니다
     * (기존 Redis 로그아웃 마커와 동일하게 "전체 기기 로그아웃" 철학을 따름).
     */
    @Transactional
    public void revokeAllForUser(final String userId) {
        final List<RefreshToken> active = refreshTokenRepository.findAllByUserIdAndRevokedYn(userId, YnUtils.N);
        for (RefreshToken token : active) {
            token.setRevokedYn(YnUtils.Y);
        }
        refreshTokenRepository.saveAll(active);
    }

    /**
     * 로그아웃 시점에 액세스 토큰이 이미 만료돼 있어도, 리프레시 토큰 쿠키로 사용자를
     * 식별해 무효화할 수 있도록 하는 헬퍼.
     */
    public Optional<String> findUserIdByRawToken(final String rawToken) {
        if (rawToken == null || rawToken.isBlank()) return Optional.empty();
        return refreshTokenRepository.findByTokenHash(sha256(rawToken)).map(RefreshToken::getUserId);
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
