package com.zemnnni.common.membership;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ErrorCode;
import com.zemnnni.common.exception.ProblemDetailWriter;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.MessageSource;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.util.AntPathMatcher;
import org.springframework.web.filter.OncePerRequestFilter;

import java.io.IOException;
import java.util.List;

/**
 * DB 에 저장된 접근 정책을 기반으로 요청을 동적으로 허용/거부하는 필터.
 *
 * Spring Security FilterChain(order -100) 이후에 서블릿 필터로 등록(order -50)되므로
 * SecurityContext 에 이미 인증 정보가 세팅된 상태에서 실행된다.
 *
 * 접근 레벨 판단 순서:
 *   1. path_pattern + http_method 로 정책 매칭 (sort_order ASC)
 *   2. 매칭 정책의 access_level 기준으로 허용/거부 판단
 *   3. 매칭 정책 없음 → ServiceProperties.defaultLevel 적용
 *
 * 단, 경로에 /admin 세그먼트가 있으면 DB 정책과 상관없이 항상 ADMIN 을 요구한다.
 * 정책 행이 빠지거나 잘못 들어가도 일반 사용자가 관리자 API 에 닿지 않게 하는 바닥선이다.
 */
public class DynamicAccessPolicyFilter extends OncePerRequestFilter {

    private static final String ROLE_ADMIN = "ROLE_ADMIN";

    private static final String ADMIN_PATH_PATTERN = "/**/admin/**";

    private final PolicyCache         policyCache;
    private final ServiceMemberChecker memberChecker;
    private final ServiceProperties   props;
    private final AntPathMatcher      matcher = new AntPathMatcher();
    private final MessageSource       messageSource;

    public DynamicAccessPolicyFilter(PolicyCache policyCache,
                                     ServiceMemberChecker memberChecker,
                                     ServiceProperties props) {
        this(policyCache, memberChecker, props, null);
    }

    /* messageSource: 거절 응답(ProblemDetail)의 detail 문구 해석용. null이면 detail 없이 code만 내린다 */
    public DynamicAccessPolicyFilter(PolicyCache policyCache,
                                     ServiceMemberChecker memberChecker,
                                     ServiceProperties props,
                                     MessageSource messageSource) {
        this.policyCache   = policyCache;
        this.memberChecker = memberChecker;
        this.props         = props;
        this.messageSource = messageSource;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request,
                                    HttpServletResponse response,
                                    FilterChain chain) throws ServletException, IOException {

        String path   = request.getServletPath();
        String method = request.getMethod();

        AccessPolicyRecord matchedPolicy = resolvePolicy(path, method);
        AccessLevel required = isAdminPath(path)
                ? AccessLevel.ADMIN
                : matchedPolicy != null ? matchedPolicy.accessLevel() : props.getDefaultLevel();

        if (required == AccessLevel.PUBLIC) {
            chain.doFilter(request, response);
            return;
        }

        Authentication auth = SecurityContextHolder.getContext().getAuthentication();
        boolean authenticated = auth != null && auth.isAuthenticated()
                && !"anonymousUser".equals(auth.getPrincipal());

        if (!authenticated) {
            sendError(request, response, CommonErrorCode.UNAUTHORIZED);
            return;
        }

        if (required == AccessLevel.AUTHENTICATED) {
            chain.doFilter(request, response);
            return;
        }

        String userId = auth.getName();
        List<String> roles = auth.getAuthorities().stream()
                .map(GrantedAuthority::getAuthority).toList();

        if (required == AccessLevel.ADMIN) {
            if (!roles.contains(ROLE_ADMIN)) {
                sendError(request, response, CommonErrorCode.ADMIN_REQUIRED);
                return;
            }
            chain.doFilter(request, response);
            return;
        }

        if (required == AccessLevel.SERVICE_GRADE) {
            /* 플랫폼 ADMIN은 서비스 등급 체크 없이 통과 */
            if (roles.contains(ROLE_ADMIN)) {
                chain.doFilter(request, response);
                return;
            }
            /* 정책에 required_grade 가 없으면 설정 오류로 거부 */
            String requiredGrade = matchedPolicy != null ? matchedPolicy.requiredGrade() : null;
            if (requiredGrade == null || requiredGrade.isBlank()) {
                sendError(request, response, CommonErrorCode.ACCESS_GRADE_MISCONFIGURED);
                return;
            }
            /* grade_master 우선순위 기반 등급 충족 여부 확인 */
            if (!memberChecker.hasGrade(userId, requiredGrade)) {
                sendError(request, response, CommonErrorCode.GRADE_REQUIRED, requiredGrade);
                return;
            }
            chain.doFilter(request, response);
            return;
        }

        /* SERVICE_MEMBER: 서비스 정회원 여부 DB 확인 */
        if (!memberChecker.isMember(userId)) {
            sendError(request, response, CommonErrorCode.SERVICE_MEMBERSHIP_REQUIRED);
            return;
        }

        chain.doFilter(request, response);
    }

    /* /admin 세그먼트가 있는 경로(끝이 /admin 인 경로 포함). /administrator 같은 이름은 해당하지 않는다 */
    private boolean isAdminPath(String path) {
        return matcher.match(ADMIN_PATH_PATTERN, path);
    }

    private AccessPolicyRecord resolvePolicy(String path, String method) {
        return policyCache.get().stream()
                .filter(p -> matchesMethod(p.httpMethod(), method)
                          && matcher.match(p.pathPattern(), path))
                .findFirst()
                .orElse(null);
    }

    private boolean matchesMethod(String policyMethod, String requestMethod) {
        return "ANY".equalsIgnoreCase(policyMethod)
                || policyMethod.equalsIgnoreCase(requestMethod);
    }

    /* 공통 예외 핸들러와 같은 ProblemDetail 본문으로 거절한다 */
    private void sendError(HttpServletRequest request, HttpServletResponse response,
                           ErrorCode errorCode, Object... args) throws IOException {
        ProblemDetailWriter.write(request, response, messageSource, errorCode, args);
    }
}
