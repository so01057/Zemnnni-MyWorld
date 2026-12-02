package com.zemnnni.auth.global;

import com.zemnnni.common.util.JwtUtils;
import io.jsonwebtoken.Claims;
import io.jsonwebtoken.JwtException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.junit.jupiter.api.Assertions.assertThrows;

class JwtUtilsTest {

    @Test
    @DisplayName("JWT 토큰 생성 및 파싱 성공 검증")
    void testJwtGenerateAndParse() {
        String userId = "01hqp15abcde1234567890efgh";
        String role = "ADMIN";

        String token = JwtUtils.generateToken(userId, role);
        assertThat(token).isNotNull();

        Claims claims = JwtUtils.parseAndValidateToken(token);
        assertThat(claims.getSubject()).isEqualTo(userId);
        assertThat(claims.get("role", String.class)).isEqualTo(role);
    }

    @Test
    @DisplayName("유효하지 않은 서명의 JWT 토큰 파싱 시 예외 처리 검증")
    void testInvalidTokenThrowsException() {
        String invalidToken = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.invalidSignature";
        assertThrows(JwtException.class, () -> {
            JwtUtils.parseAndValidateToken(invalidToken);
        });
    }
}
