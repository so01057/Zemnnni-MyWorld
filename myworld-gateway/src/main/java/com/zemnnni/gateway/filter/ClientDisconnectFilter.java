package com.zemnnni.gateway.filter;

import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.http.server.reactive.ServerHttpRequestDecorator;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Flux;
import reactor.core.publisher.Mono;
import reactor.netty.channel.AbortedException;

import java.io.IOException;

/**
 * @작성자 : zemnnni
 * @파일명 : ClientDisconnectFilter
 * @작성일 : 2026-12-26
 * @설명 : 사용자가 본문을 보내다 끊은 요청을 알아볼 수 있게 한다(T-119). 사용자 연결과 뒤 서비스 연결은 끊길 때 같은 종류의 예외를 낼 수
 *        있어 종류로는 가를 수 없다. 그래서 사용자의 요청 본문을 읽다 난 예외 객체를 exchange에 적어 두고, 오류 처리기가 받은 예외가 바로
 *        그 객체인지 본다.
 */
@Component
public class ClientDisconnectFilter implements GlobalFilter, Ordered {

    private static final String BODY_ERROR_ATTR = ClientDisconnectFilter.class.getName() + ".bodyError";
    private static final int MAX_CAUSES = 5;

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        ServerHttpRequestDecorator request = new ServerHttpRequestDecorator(exchange.getRequest()) {
            @Override
            public Flux<DataBuffer> getBody() {
                return super.getBody().doOnError(ClientDisconnectFilter::isDisconnect,
                        error -> exchange.getAttributes().put(BODY_ERROR_ATTR, error));
            }
        };
        return chain.filter(exchange.mutate().request(request).build());
    }

    /* 연결을 지키는 필터(UpstreamConnectionGuardFilter)와 NettyWriteResponseFilter 사이에 들지 않게 그 바깥에 둔다 */
    @Override
    public int getOrder() {
        return Ordered.HIGHEST_PRECEDENCE + 3;
    }

    private static boolean isDisconnect(final Throwable error) {
        return error instanceof AbortedException || error instanceof IOException;
    }

    /* 이 예외나 그 원인이 사용자의 요청 본문을 읽다 난 바로 그 예외인지. 적힌 것이 없으면 아니라고 본다 */
    static boolean causedByClient(final ServerWebExchange exchange, final Throwable ex) {
        Object bodyError = exchange.getAttributes().get(BODY_ERROR_ATTR);
        Throwable current = bodyError == null ? null : ex;
        for (int depth = 0; current != null && depth < MAX_CAUSES; depth++) {
            if (current == bodyError) {
                return true;
            }
            current = current.getCause();
        }
        return false;
    }
}
