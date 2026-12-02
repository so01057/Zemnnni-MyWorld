package com.zemnnni.common.auth;

import org.springframework.security.core.AuthenticatedPrincipal;

/**
 * 게이트웨이가 JWT를 검증하고 주입한 X-User-Id, X-User-Role 헤더로 만든 인증 사용자 객체.
 * HeaderAuthenticationFilter가 SecurityContext의 principal로 등록하며, 컨트롤러는
 * {@code @AuthenticationPrincipal AuthUser}로 받는다. 비인증 요청이면 컨트롤러에는 null이 들어온다.
 * getName()이 사용자 ID를 반환하므로 Authentication.getName()과 SpEL authentication.name도 사용자 ID다.
 */
public class AuthUser implements AuthenticatedPrincipal {

    private final String id;
    private final String role;

    public AuthUser(String id, String role) {
        this.id = id;
        this.role = role;
    }

    public String getId() {
        return id;
    }

    public String getRole() {
        return role;
    }

    @Override
    public String getName() {
        return id;
    }

    public boolean isAdmin() {
        return "ADMIN".equalsIgnoreCase(role) || "ROLE_ADMIN".equalsIgnoreCase(role);
    }

    public boolean isAuthenticated() {
        return id != null && !id.isBlank();
    }
}
