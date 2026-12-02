/* ==========================================================================
   [myworld-common] 전사 공통 JwtUtils 유틸리티 클래스 (JwtUtils.java)
   ========================================================================== */

package com.zemnnni.common.util;

import io.jsonwebtoken.Claims;
import io.jsonwebtoken.Jws;
import io.jsonwebtoken.Jwts;
import io.jsonwebtoken.security.Keys;

import javax.crypto.SecretKey;
import java.nio.charset.StandardCharsets;
import java.util.Date;

/**
 * [JwtUtils] HS256 알고리즘 기반 JWT 토큰 생성, 서명 검증 및 클레임 파싱을 위한 공통 자바 유틸리티 클래스.
 *
 * <p>이 클래스는 JJWT 0.12.x 규격에 맞추어 작성되었으며, API Gateway 와 Auth 서비스 양측에서 
 * 동일한 비밀키를 사용해 토큰의 무결성을 검증할 수 있도록 지원합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
public final class JwtUtils {

    /* 액세스 토큰 수명(분) 기본값. 환경변수 JWT_ACCESS_TOKEN_MINUTES로 바꾼다(1~1440).
       목표는 15분이지만, 프론트가 만료 시 조용히 재발급·재시도하기 전까지는 60분을 유지한다(MIGRATION_PLAN D-3) */
    private static final long DEFAULT_EXPIRATION_MINUTES = 60L;

    private static final long EXPIRATION_TIME_MS = resolveExpirationMinutes(System.getenv("JWT_ACCESS_TOKEN_MINUTES")) * 60_000L;

    private static final SecretKey SECRET_KEY;

    static {
        /* 서명 키는 환경 변수 JWT_SECRET 에서만 받는다. 코드에 기본값을 두면 누구나 토큰을 위조할 수 있다. */
        String rawSecret = System.getenv("JWT_SECRET");
        if (rawSecret == null || rawSecret.getBytes(StandardCharsets.UTF_8).length < 32) {
            throw new IllegalStateException("[JwtUtils] JWT_SECRET 환경 변수가 없거나 32바이트보다 짧습니다.");
        }
        SECRET_KEY = Keys.hmacShaKeyFor(rawSecret.getBytes(StandardCharsets.UTF_8));
    }

    /**
     * 서명 키가 설정됐는지 확인한다. 클래스 초기화를 기동 시점에 일으켜, 키가 없으면 첫 요청이 아니라 기동에서 실패하게 한다.
     */
    public static void requireSecret() {
        if (SECRET_KEY == null) {
            throw new IllegalStateException("[JwtUtils] 서명 키가 초기화되지 않았습니다.");
        }
    }

    /* 환경변수 값 해석: 비었거나 숫자가 아니거나 범위(1~1440분) 밖이면 기본값 */
    static long resolveExpirationMinutes(final String raw) {
        if (raw == null || raw.isBlank()) {
            return DEFAULT_EXPIRATION_MINUTES;
        }
        try {
            long minutes = Long.parseLong(raw.trim());
            return (minutes >= 1 && minutes <= 1440) ? minutes : DEFAULT_EXPIRATION_MINUTES;
        } catch (NumberFormatException e) {
            return DEFAULT_EXPIRATION_MINUTES;
        }
    }

    private JwtUtils() {
        throw new UnsupportedOperationException("[JwtUtils] 유틸리티 클래스는 수동으로 인스턴스화할 수 없습니다.");
    }

    /**
     * 회원 고유 ID와 역할을 바탕으로 서명된 JWT 액세스 토큰을 생성합니다(수명: JWT_ACCESS_TOKEN_MINUTES, 기본 60분).
     *
     * @param userId 회원 식별 고유 ID (ULID)
     * @param role 회원 등급 역할 (USER, PREMIUM, ADMIN 등)
     * @return 서명 완료된 JWT 문자열
     */
    public static String generateToken(final String userId, final String role) {
        final Date now = new Date();
        final Date expiryDate = new Date(now.getTime() + EXPIRATION_TIME_MS);

        return Jwts.builder()
                .subject(userId)
                .claim("role", role)
                .issuedAt(now)
                .expiration(expiryDate)
                .signWith(SECRET_KEY)
                .compact();
    }

    /**
     * 외부에서 전달받은 JWT 토큰의 서명(Signature) 및 만료 시간을 검증한 후 페이로드 클레임을 추출합니다.
     *
     * @param token 검증 대상 JWT 토큰 (Bearer 접두사가 배제된 순수 문자열)
     * @return 검증 완료된 Claims 객체
     * @throws io.jsonwebtoken.JwtException 서명 예외, 만료 예외, 구조 위조 예외 발생 시 던져짐
     */
    public static Claims parseAndValidateToken(final String token) {
        final Jws<Claims> jws = Jwts.parser()
                .verifyWith(SECRET_KEY)
                .build()
                .parseSignedClaims(token);

        return jws.getPayload();
    }

    /**
     * 발급 토큰의 만료 유효시간(밀리초)을 반환합니다.
     * 로그아웃 무효화 마커의 TTL을 토큰 최대 수명과 일치시키는 용도로 사용됩니다.
     *
     * @return 토큰 만료 유효시간 (밀리초)
     */
    public static long getExpirationTimeMs() {
        return EXPIRATION_TIME_MS;
    }
}
