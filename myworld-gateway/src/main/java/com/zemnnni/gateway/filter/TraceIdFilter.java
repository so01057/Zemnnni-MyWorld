package com.zemnnni.gateway.filter;

import com.zemnnni.common.trace.TraceId;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;


/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdFilter
 * @작성일 : 2026-10-24
 * @설명 : 요청 추적 ID(X-Trace-Id)를 만들어 하위 서비스로 전파하고 응답 헤더로 돌려준다. 클라이언트가 보낸 값은 형식이 맞을 때만 이어 쓰고(로그 주입 방지), 없거나 이상하면 새로 만든다. 서비스의 TraceIdFilter가 이 값을 MDC에 넣어 로그와 에러 응답(traceId)에 같은 값이 남는다.
 */
@Component
public class TraceIdFilter implements GlobalFilter, Ordered {

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        String incoming = exchange.getRequest().getHeaders().getFirst(TraceId.HEADER);
        String traceId = TraceId.acceptOrGenerate(incoming);
        ServerHttpRequest request = exchange.getRequest().mutate()
                .headers(headers -> headers.set(TraceId.HEADER, traceId))
                .build();
        exchange.getResponse().getHeaders().set(TraceId.HEADER, traceId);
        return chain.filter(exchange.mutate().request(request).build());
    }

    @Override
    public int getOrder() {
        /* 위조 헤더 세척(HeaderSanitizerFilter) 직후, 인증(JwtAuthorizationFilter) 전에 실행해 거절 응답에도 같은 ID를 쓴다 */
        return Ordered.HIGHEST_PRECEDENCE + 1;
    }
}
