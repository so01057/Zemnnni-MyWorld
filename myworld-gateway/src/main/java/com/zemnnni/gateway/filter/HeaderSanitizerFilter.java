/**
 * @작성자 : jaemin.shin
 * @파일명 : HeaderSanitizerFilter
 * @작성일 : 2026-06-02
 * @설명 : 외부 유입 HTTP 요청 헤더에서 게이트웨이만 붙이는 식별 헤더(X-User-*, X-Auth-Method, X-Api-Key-Id)를 세척하여 인젝션을 방어하고, Connection에는 연결 관리용 이름만 남기는 전방 필터
 */
package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.http.HttpHeaders;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.util.List;
import java.util.Locale;
import java.util.Set;

@Component
public class HeaderSanitizerFilter implements GlobalFilter, Ordered {

    /* 게이트웨이만 붙이는 헤더. 서비스는 이 값을 그대로 믿는다 */
    private static final List<String> IDENTITY_HEADERS = List.of(AuthConstants.HEADER_USER_ID, AuthConstants.HEADER_USER_ROLE,
            JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT, JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP,
            JwtAuthorizationFilter.HEADER_AUTH_METHOD, JwtAuthorizationFilter.HEADER_API_KEY_ID);
    /* Connection에 남기는 연결 관리용 이름 */
    private static final Set<String> KEPT_CONNECTION_OPTIONS = Set.of("close", "keep-alive", "upgrade");

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();

        /* 1. 외부 클라이언트가 직접 심어 보낸 식별 헤더(IDENTITY_HEADERS) 강제 제거 (세척).
           HttpHeaders는 이름의 대소문자를 가리지 않고, remove는 같은 이름으로 여러 번 온 값을 모두 지운다 */
        ServerHttpRequest sanitizedRequest = request.mutate()
                .headers(headers -> {
                    IDENTITY_HEADERS.forEach(headers::remove);
                    keepKnownConnectionOptions(headers);
                })
                .build();

        /* 2. [가이드 확장 대책] 실제 프로덕션에서는 이 자리에 JWT 검증 로직이 들어갑니다.
           검증 후, 게이트웨이가 디코딩해낸 유효한 값을 X-User-Id, X-User-Role 에 덮어씌웁니다. */
        
        return chain.filter(exchange.mutate().request(sanitizedRequest).build());
    }

    /* 연결 관리용 이름만 남기고, 남는 것이 없으면 헤더를 지운다. getConnection은 쉼표로 이은 값과 여러 줄로 온 값을 모두 나눠 준다 */
    private static void keepKnownConnectionOptions(final HttpHeaders headers) {
        List<String> kept = headers.getConnection().stream()
                .filter(option -> KEPT_CONNECTION_OPTIONS.contains(option.toLowerCase(Locale.ROOT)))
                .toList();
        if (kept.isEmpty()) {
            headers.remove(HttpHeaders.CONNECTION);
        } else {
            headers.setConnection(kept);
        }
    }

    @Override
    public int getOrder() {
        /* 모든 필터 중 가장 최우선(최전방)으로 실행되도록 설정 */
        return Ordered.HIGHEST_PRECEDENCE;
    }
}
