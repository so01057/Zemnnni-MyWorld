package com.zemnnni.common.membership;

import com.zemnnni.common.auth.AuthUser;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.mock.web.MockFilterChain;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : DynamicAccessPolicyFilterTest
 * @작성일 : 2026-10-22
 * @설명 : principal이 AuthUser로 바뀐 뒤에도 경로 정책(AUTHENTICATED/ADMIN/SERVICE_MEMBER) 판정이 그대로인지 검증 (A-2 TC-006),
 *        거절 응답이 ProblemDetail(code·traceId) 형식인지 검증 (A-3 TC-008)
 */
@ExtendWith(MockitoExtension.class)
class DynamicAccessPolicyFilterTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock
    private PolicyCache policyCache;

    @Mock
    private ServiceMemberChecker memberChecker;

    private DynamicAccessPolicyFilter filter;

    @BeforeEach
    void setUp() {
        filter = new DynamicAccessPolicyFilter(policyCache, memberChecker, new ServiceProperties());
        given(policyCache.get()).willReturn(List.of(
                new AccessPolicyRecord("p1", "/api/v1/plan/admin/**", "ANY", AccessLevel.ADMIN, null, "관리자", 1),
                new AccessPolicyRecord("p2", "/api/v1/plan/members/**", "ANY", AccessLevel.SERVICE_MEMBER, null, "정회원", 2),
                new AccessPolicyRecord("p3", "/api/v1/plan/**", "ANY", AccessLevel.AUTHENTICATED, null, "로그인", 3)
        ));
    }

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    private void login(String role) {
        SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                new AuthUser(USER_ID, role), null, List.of(new SimpleGrantedAuthority(role))));
    }

    private MockHttpServletResponse call(String path, MockFilterChain chain) throws Exception {
        MockHttpServletRequest request = new MockHttpServletRequest("GET", path);
        request.setServletPath(path);
        MockHttpServletResponse response = new MockHttpServletResponse();
        filter.doFilter(request, response, chain);
        return response;
    }

    @Test
    @DisplayName("로그인 사용자는 AUTHENTICATED 경로를 통과한다")
    void authenticatedPathPasses() throws Exception {
        /* given */
        login("ROLE_USER");
        MockFilterChain chain = new MockFilterChain();

        /* when */
        MockHttpServletResponse response = call("/api/v1/plan/events", chain);

        /* then */
        assertThat(chain.getRequest()).isNotNull();
        assertThat(response.getStatus()).isEqualTo(200);
    }

    @Test
    @DisplayName("비로그인 요청은 AUTHENTICATED 경로에서 401로 거절된다")
    void anonymousRejected() throws Exception {
        /* given */
        MockFilterChain chain = new MockFilterChain();

        /* when */
        MockHttpServletResponse response = call("/api/v1/plan/events", chain);

        /* then: 공통 예외 핸들러와 같은 ProblemDetail 본문 */
        assertThat(chain.getRequest()).isNull();
        assertThat(response.getStatus()).isEqualTo(401);
        assertThat(response.getContentType()).startsWith("application/problem+json");
        assertThat(response.getContentAsString()).contains("\"code\":\"COMMON401\"", "\"status\":401", "\"traceId\"");
    }

    @Test
    @DisplayName("일반 사용자는 ADMIN 경로에서 403으로 거절되고 관리자는 통과한다")
    void adminPathRequiresAdmin() throws Exception {
        /* given */
        login("ROLE_USER");
        MockFilterChain userChain = new MockFilterChain();

        /* when */
        MockHttpServletResponse userResponse = call("/api/v1/plan/admin/access-policies", userChain);

        /* then */
        assertThat(userChain.getRequest()).isNull();
        assertThat(userResponse.getStatus()).isEqualTo(403);
        assertThat(userResponse.getContentAsString()).contains("\"code\":\"COMMON106\"");

        /* given */
        SecurityContextHolder.clearContext();
        login("ROLE_ADMIN");
        MockFilterChain adminChain = new MockFilterChain();

        /* when */
        call("/api/v1/plan/admin/access-policies", adminChain);

        /* then */
        assertThat(adminChain.getRequest()).isNotNull();
    }

    @Test
    @DisplayName("SERVICE_MEMBER 경로는 principal의 사용자 ID로 정회원 여부를 확인한다")
    void serviceMemberUsesUserId() throws Exception {
        /* given */
        login("ROLE_USER");
        given(memberChecker.isMember(USER_ID)).willReturn(true);
        MockFilterChain chain = new MockFilterChain();

        /* when */
        call("/api/v1/plan/members/me", chain);

        /* then */
        verify(memberChecker).isMember(USER_ID);
        assertThat(chain.getRequest()).isNotNull();
    }

    @Test
    @DisplayName("관리자 정책 행이 없어도 /admin 경로는 일반 사용자를 403으로 거절한다")
    void adminPathWithoutAdminPolicyStillRequiresAdmin() throws Exception {
        /* given: invest·plan처럼 /admin 정책 행이 없고 넓은 AUTHENTICATED 정책만 있는 경우 */
        given(policyCache.get()).willReturn(List.of(
                new AccessPolicyRecord("p9", "/api/v1/**", "ANY", AccessLevel.AUTHENTICATED, null, "로그인", 1)));
        login("ROLE_USER");

        /* when */
        MockFilterChain gradesChain = new MockFilterChain();
        MockHttpServletResponse gradesResponse = call("/api/v1/invest/admin/grades", gradesChain);
        MockFilterChain rootChain = new MockFilterChain();
        MockHttpServletResponse rootResponse = call("/api/v1/invest/admin", rootChain);

        /* then */
        assertThat(gradesChain.getRequest()).isNull();
        assertThat(gradesResponse.getStatus()).isEqualTo(403);
        assertThat(gradesResponse.getContentAsString()).contains("\"code\":\"COMMON106\"");
        assertThat(rootChain.getRequest()).isNull();
        assertThat(rootResponse.getStatus()).isEqualTo(403);
    }

    @Test
    @DisplayName("관리자는 정책 행이 없는 /admin 경로도 통과하고, /admin 세그먼트가 아닌 경로는 강제하지 않는다")
    void adminFloorOnlyForAdminSegment() throws Exception {
        /* given */
        given(policyCache.get()).willReturn(List.of(
                new AccessPolicyRecord("p9", "/api/v1/**", "ANY", AccessLevel.AUTHENTICATED, null, "로그인", 1)));
        login("ROLE_ADMIN");
        MockFilterChain adminChain = new MockFilterChain();

        /* when */
        call("/api/v1/invest/admin/grades", adminChain);

        /* then */
        assertThat(adminChain.getRequest()).isNotNull();

        /* given */
        SecurityContextHolder.clearContext();
        login("ROLE_USER");
        MockFilterChain userChain = new MockFilterChain();

        /* when */
        call("/api/v1/invest/administrators-guide", userChain);

        /* then */
        assertThat(userChain.getRequest()).isNotNull();
    }
}
