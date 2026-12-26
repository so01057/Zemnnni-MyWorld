package com.zemnnni.gateway.filter;

import java.util.Optional;

/**
 * @작성자 : zemnnni
 * @파일명 : PublicAuthPathGroup
 * @작성일 : 2026-12-26
 * @설명 : auth 서비스로 가는 경로를 요청 수 제한의 묶음으로 나눈다. 경로는 JwtAuthorizationFilter의 모양 검사를 지난 디코드한 경로다.
 *        이름을 적어 두지 않은 auth 경로는 OTHER라서, 공개 경로를 새로 열어도 제한 없이 열리지 않는다.
 */
enum PublicAuthPathGroup {

    LOGIN,
    REFRESH,
    LOOKUP,
    OTHER;

    static Optional<PublicAuthPathGroup> of(final String method, final String path) {
        if ("POST".equals(method)) {
            if ("/api/v1/auth/login".equals(path) || "/api/v1/users".equals(path)) {
                return Optional.of(LOGIN);
            }
            if ("/api/v1/auth/silent".equals(path)) {
                return Optional.of(REFRESH);
            }
        }
        if (path.startsWith("/api/v1/auth/oauth/pending/") || path.startsWith("/api/v1/auth/oauth/confirm/")
                || "/api/v1/auth/oauth/register".equals(path) || "/api/v1/users/check-exists".equals(path)) {
            return Optional.of(LOOKUP);
        }
        boolean authService = isUnder("/api/v1/auth", path) || isUnder("/api/v1/users", path) || isUnder("/api/v1/portal", path)
                || isUnder("/oauth2", path) || isUnder("/login/oauth2", path);
        return authService ? Optional.of(OTHER) : Optional.empty();
    }

    int perMinute(final AuthRateLimitProperties limits) {
        return switch (this) {
            case LOGIN -> limits.loginPerMinute();
            case REFRESH -> limits.refreshPerMinute();
            case LOOKUP -> limits.lookupPerMinute();
            case OTHER -> limits.otherPerMinute();
        };
    }

    private static boolean isUnder(final String prefix, final String path) {
        return path.equals(prefix) || path.startsWith(prefix + "/");
    }
}
