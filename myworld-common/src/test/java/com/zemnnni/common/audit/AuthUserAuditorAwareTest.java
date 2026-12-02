package com.zemnnni.common.audit;

import com.zemnnni.common.auth.AuthUser;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.security.authentication.AnonymousAuthenticationToken;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : AuthUserAuditorAwareTest
 * @작성일 : 2026-10-24
 * @설명 : 감사 사용자가 인증 principal(AuthUser)의 ID, 그 밖에는 "system"으로 정해지는지 검증 (A-4 TC-001·002)
 */
class AuthUserAuditorAwareTest {

    private final AuthUserAuditorAware auditorAware = new AuthUserAuditorAware();

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("AuthUser로 인증된 요청이면 그 사용자 ID가 감사 사용자다")
    void authUserIdIsAuditor() {
        /* given */
        SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                new AuthUser("01hqp15user000000000000000", "ROLE_USER"), null, List.of(new SimpleGrantedAuthority("ROLE_USER"))));

        /* when & then */
        assertThat(auditorAware.getCurrentAuditor()).contains("01hqp15user000000000000000");
    }

    @Test
    @DisplayName("인증 정보가 없으면(스케줄러·비로그인) 감사 사용자는 system이다")
    void noAuthenticationIsSystem() {
        assertThat(auditorAware.getCurrentAuditor()).contains(AuthUserAuditorAware.SYSTEM_AUDITOR);
    }

    @Test
    @DisplayName("principal이 AuthUser가 아니면(익명·소셜 로그인 진행 중) 감사 사용자는 system이다")
    void nonAuthUserPrincipalIsSystem() {
        /* given */
        SecurityContextHolder.getContext().setAuthentication(new AnonymousAuthenticationToken(
                "key", "anonymousUser", List.of(new SimpleGrantedAuthority("ROLE_ANONYMOUS"))));

        /* when & then */
        assertThat(auditorAware.getCurrentAuditor()).contains(AuthUserAuditorAware.SYSTEM_AUDITOR);
    }
}
