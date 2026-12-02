/**
 * @작성자 : jaemin.shin
 * @파일명 : HeaderSanitizerFilter
 * @작성일 : 2026-06-02
 * @설명 : 외부 유입 HTTP 요청 헤더에서 커스텀 X-User-* 정보를 세척하여 인젝션을 방어하는 전방 필터
 */
package com.zemnnni.gateway.filter;

import com.zemnnni.common.constants.AuthConstants;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

@Component
public class HeaderSanitizerFilter implements GlobalFilter, Ordered {

    @Override
    public Mono<Void> filter(ServerWebExchange exchange, GatewayFilterChain chain) {
        ServerHttpRequest request = exchange.getRequest();

        /* 1. 외부 클라이언트가 직접 심어 보낸 X-User-Id, X-User-Role 위조 헤더 강제 제거 (세척) */
        ServerHttpRequest sanitizedRequest = request.mutate()
                .headers(headers -> {
                    headers.remove(AuthConstants.HEADER_USER_ID);
                    headers.remove(AuthConstants.HEADER_USER_ROLE);
                })
                .build();

        /* 2. [가이드 확장 대책] 실제 프로덕션에서는 이 자리에 JWT 검증 로직이 들어갑니다.
           검증 후, 게이트웨이가 디코딩해낸 유효한 값을 X-User-Id, X-User-Role 에 덮어씌웁니다. */
        
        return chain.filter(exchange.mutate().request(sanitizedRequest).build());
    }

    @Override
    public int getOrder() {
        /* 모든 필터 중 가장 최우선(최전방)으로 실행되도록 설정 */
        return Ordered.HIGHEST_PRECEDENCE;
    }
}
