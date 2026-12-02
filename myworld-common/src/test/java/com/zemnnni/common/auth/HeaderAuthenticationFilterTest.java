package com.zemnnni.common.auth;

import com.zemnnni.common.constants.AuthConstants;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : HeaderAuthenticationFilterTest
 * @작성일 : 2026-10-22
 * @설명 : 게이트웨이 헤더(X-User-Id, X-User-Role)로 SecurityContext에 AuthUser principal을 등록하는지 검증 (A-2 TC-001, TC-002)
 */
class HeaderAuthenticationFilterTest {

    private final HeaderAuthenticationFilter filter = new HeaderAuthenticationFilter();

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("사용자 ID와 역할 헤더가 있으면 principal로 AuthUser가 등록되고 getName()은 사용자 ID다")
    void registersAuthUserPrincipal() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest();
        request.addHeader(AuthConstants.HEADER_USER_ID, "01hqp15user000000000000000");
        request.addHeader(AuthConstants.HEADER_USER_ROLE, "USER");

        /* when */
        filter.doFilter(request, new MockHttpServletResponse(), new MockFilterChain());

        /* then */
        Authentication auth = SecurityContextHolder.getContext().getAuthentication();
        assertThat(auth).isNotNull();
        assertThat(auth.getPrincipal()).isInstanceOf(AuthUser.class);
        AuthUser user = (AuthUser) auth.getPrincipal();
        assertThat(user.getId()).isEqualTo("01hqp15user000000000000000");
        assertThat(user.getRole()).isEqualTo("ROLE_USER");
        assertThat(auth.getName()).isEqualTo("01hqp15user000000000000000");
        assertThat(auth.getAuthorities()).extracting(GrantedAuthority::getAuthority).containsExactly("ROLE_USER");
    }

    @Test
    @DisplayName("이미 ROLE_ 접두사가 있는 역할은 그대로 쓰고 관리자로 판별된다")
    void keepsRolePrefixAndDetectsAdmin() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest();
        request.addHeader(AuthConstants.HEADER_USER_ID, "01hqp15admin00000000000000");
        request.addHeader(AuthConstants.HEADER_USER_ROLE, "ROLE_ADMIN");

        /* when */
        filter.doFilter(request, new MockHttpServletResponse(), new MockFilterChain());

        /* then */
        AuthUser user = (AuthUser) SecurityContextHolder.getContext().getAuthentication().getPrincipal();
        assertThat(user.getRole()).isEqualTo("ROLE_ADMIN");
        assertThat(user.isAdmin()).isTrue();
    }

    @Test
    @DisplayName("역할 헤더가 없으면 인증 정보를 등록하지 않는다")
    void skipsWhenRoleMissing() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest();
        request.addHeader(AuthConstants.HEADER_USER_ID, "01hqp15user000000000000000");

        /* when */
        filter.doFilter(request, new MockHttpServletResponse(), new MockFilterChain());

        /* then */
        assertThat(SecurityContextHolder.getContext().getAuthentication()).isNull();
    }

    @Test
    @DisplayName("사용자 ID 헤더가 없으면 인증 정보를 등록하지 않는다")
    void skipsWhenUserIdMissing() throws Exception {
        /* given */
        MockHttpServletRequest request = new MockHttpServletRequest();
        request.addHeader(AuthConstants.HEADER_USER_ROLE, "USER");

        /* when */
        filter.doFilter(request, new MockHttpServletResponse(), new MockFilterChain());

        /* then */
        assertThat(SecurityContextHolder.getContext().getAuthentication()).isNull();
    }
}
