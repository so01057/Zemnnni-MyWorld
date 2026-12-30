package com.zemnnni.gateway.filter;

import java.util.Arrays;
import java.util.Collection;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyPermission
 * @작성일 : 2026-12-31
 * @설명 : 개인 API 키의 scope마다 부를 수 있는 방식과 경로. 여기 없는 경로는 어떤 키로도 닿지 못한다.
 *        경로는 JwtAuthorizationFilter의 모양 검사를 지난 디코드한 경로와 글자 그대로 같아야 한다.
 *        키로 온 요청에는 X-User-Role이 없다. 역할을 보는 서비스의 경로를 더하려면 그것부터 정한다.
 */
enum ApiKeyPermission {

    NOTIFY_SEND("notify:send", "POST", "/api/v1/notify/send");

    private final String scope;
    private final String method;
    private final String path;

    ApiKeyPermission(final String scope, final String method, final String path) {
        this.scope = scope;
        this.method = method;
        this.path = path;
    }

    static boolean allows(final Collection<String> scopes, final String method, final String path) {
        return Arrays.stream(values()).anyMatch(permission -> scopes.contains(permission.scope)
                && permission.method.equals(method) && permission.path.equals(path));
    }
}
