/**
 * @작성자 : jaemin.shin
 * @파일명 : HeaderSanitizerFilter
 * @작성일 : 2026-06-02
 * @설명 : 외부 유입 HTTP 요청 헤더에서 게이트웨이만 붙이는 식별 헤더(X-User-*, X-Auth-Method, X-Api-Key-Id)를 세척하여 인젝션을 방어하는 전방 필터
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

@Component
public class HeaderSanitizerFilter implements GlobalFilter, Ordered {

    /* 게이트웨이만 붙이는 헤더. 서비스는 이 값을 그대로 믿는다 */
    private static final List<String> IDENTITY_HEADERS = List.of(AuthConstants.HEADER_USER_ID, AuthConstants.HEADER_USER_ROLE,
            JwtAuthorizationFilter.HEADER_USER_TOKEN_IAT, JwtAuthorizationFilter.HEADER_USER_TOKEN_EXP,
            JwtAuthorizationFilter.HEADER_AUTH_METHOD, JwtAuthorizationFilter.HEADER_API_KEY_ID);

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();

        /* 1. 외부 클라이언트가 직접 심어 보낸 식별 헤더 강제 제거 (세척).
           HttpHeaders는 이름의 대소문자를 가리지 않고, remove는 같은 이름으로 여러 번 온 값을 모두 지운다 */
        ServerHttpRequest sanitizedRequest = request.mutate()
                .headers(headers -> {
                    IDENTITY_HEADERS.forEach(headers::remove);
                    keepIdentityHeadersOnForward(headers);
                })
                .build();

        /* 2. [가이드 확장 대책] 실제 프로덕션에서는 이 자리에 JWT 검증 로직이 들어갑니다.
           검증 후, 게이트웨이가 디코딩해낸 유효한 값을 X-User-Id, X-User-Role 에 덮어씌웁니다. */
        
        return chain.filter(exchange.mutate().request(sanitizedRequest).build());
    }

    /* Spring Cloud Gateway는 Connection에 적힌 이름의 헤더를 넘기기 직전에 지운다. 게이트웨이가 붙인 값이 지워지지 않게 그 이름을 뺀다 */
    private static void keepIdentityHeadersOnForward(final HttpHeaders headers) {
        List<String> options = headers.getConnection();
        List<String> kept = options.stream().filter(option -> IDENTITY_HEADERS.stream().noneMatch(option::equalsIgnoreCase)).toList();
        if (kept.size() < options.size()) {
            headers.setConnection(kept);
        }
    }

    @Override
    public int getOrder() {
        /* 모든 필터 중 가장 최우선(최전방)으로 실행되도록 설정 */
        return Ordered.HIGHEST_PRECEDENCE;
    }
}
