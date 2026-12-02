package com.zemnnni.common.auth;

import com.zemnnni.common.constants.AuthConstants;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;
import java.util.List;

/**
 * 게이트웨이가 주입한 X-User-Id / X-User-Role 헤더를 읽어
 * Spring Security SecurityContext 에 Authentication 을 등록하는 필터.
 *
 * 모든 내부 서비스(portfolio, sync 등)의 SecurityConfig 에서 공통으로 사용.
 * auth-service 도 같은 필터를 쓴다. JWT 검증은 게이트웨이만 하고, 서비스는 게이트웨이가 넣은 헤더만 믿는다.
 */
public class HeaderAuthenticationFilter extends OncePerRequestFilter {

    @Override
    protected void doFilterInternal(HttpServletRequest request,
                                    HttpServletResponse response,
                                    FilterChain filterChain) throws ServletException, IOException {
        String userId = request.getHeader(AuthConstants.HEADER_USER_ID);
        String role   = request.getHeader(AuthConstants.HEADER_USER_ROLE);

        if (userId != null && !userId.isBlank() && role != null && !role.isBlank()) {
            String normalizedRole = role.startsWith("ROLE_") ? role : "ROLE_" + role.toUpperCase();
            /* principal은 AuthUser - 컨트롤러가 @AuthenticationPrincipal AuthUser로 받는다(getName()은 userId) */
            UsernamePasswordAuthenticationToken auth = new UsernamePasswordAuthenticationToken(
                    new AuthUser(userId, normalizedRole), null, List.of(new SimpleGrantedAuthority(normalizedRole))
            );
            SecurityContextHolder.getContext().setAuthentication(auth);
        }

        filterChain.doFilter(request, response);
    }
}
