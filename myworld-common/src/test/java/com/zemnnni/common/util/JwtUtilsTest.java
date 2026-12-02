package com.zemnnni.common.util;

import io.jsonwebtoken.Claims;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : JwtUtilsTest
 * @작성일 : 2026-10-24
 * @설명 : 액세스 토큰 수명 설정값 해석과 발급 토큰의 만료 시각이 설정 수명과 같은지 검증 (D-3)
 */
class JwtUtilsTest {

    @Test
    @DisplayName("수명 설정이 비었거나 숫자가 아니거나 1~1440분 밖이면 기본 60분을 쓴다")
    void resolvesExpirationMinutes() {
        assertThat(JwtUtils.resolveExpirationMinutes(null)).isEqualTo(60);
        assertThat(JwtUtils.resolveExpirationMinutes(" ")).isEqualTo(60);
        assertThat(JwtUtils.resolveExpirationMinutes("abc")).isEqualTo(60);
        assertThat(JwtUtils.resolveExpirationMinutes("0")).isEqualTo(60);
        assertThat(JwtUtils.resolveExpirationMinutes("1441")).isEqualTo(60);
        assertThat(JwtUtils.resolveExpirationMinutes(" 15 ")).isEqualTo(15);
    }

    @Test
    @DisplayName("발급한 토큰의 만료 시각은 발급 시각 + 설정 수명이고, 같은 키로 검증된다")
    void tokenExpiresAfterConfiguredLifetime() {
        String token = JwtUtils.generateToken("01hqp15user000000000000000", "ROLE_USER");

        Claims claims = JwtUtils.parseAndValidateToken(token);

        long lifetimeMs = claims.getExpiration().getTime() - claims.getIssuedAt().getTime();
        assertThat(lifetimeMs).isEqualTo(JwtUtils.getExpirationTimeMs());
        assertThat(claims.getSubject()).isEqualTo("01hqp15user000000000000000");
        assertThat(claims.get("role", String.class)).isEqualTo("ROLE_USER");
    }
}
