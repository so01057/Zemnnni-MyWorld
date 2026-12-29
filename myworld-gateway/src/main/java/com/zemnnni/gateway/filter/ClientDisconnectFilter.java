package com.zemnnni.gateway.filter;

import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.Ordered;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.http.HttpHeaders;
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
 *        그 객체인지 본다. 끊긴 요청은 오류가 처리기에 닿기 전에 취소로 끝날 수도 있어, 본문을 다 받기 전에 응답 없이
 *        취소된 요청은 여기서 같은 줄을 남긴다.
 */
@Component
public class ClientDisconnectFilter implements GlobalFilter, Ordered {

    private static final String BODY_ERROR_ATTR = ClientDisconnectFilter.class.getName() + ".bodyError";
    private static final String BODY_DONE_ATTR = ClientDisconnectFilter.class.getName() + ".bodyDone";
    private static final int MAX_CAUSES = 5;

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        ServerHttpRequestDecorator request = new ServerHttpRequestDecorator(exchange.getRequest()) {
            @Override
            public Flux<DataBuffer> getBody() {
                return super.getBody()
                        .doOnComplete(() -> exchange.getAttributes().put(BODY_DONE_ATTR, Boolean.TRUE))
                        .doOnError(ClientDisconnectFilter::isDisconnect,
                                error -> exchange.getAttributes().put(BODY_ERROR_ATTR, error));
            }
        };
        return chain.filter(exchange.mutate().request(request).build())
                .doOnCancel(() -> logCancelled(exchange));
    }

    /* 본문을 읽기 전이나 읽던 중에 취소되면 본문의 예외가 없을 수 있다. 그래서 본문을 다 받았는지로 가른다 */
    private static void logCancelled(final ServerWebExchange exchange) {
        if (exchange.getResponse().isCommitted() || exchange.getAttributes().containsKey(BODY_DONE_ATTR)
                || !hasBody(exchange.getRequest().getHeaders())) {
            return;
        }
        Object bodyError = exchange.getAttributes().get(BODY_ERROR_ATTR);
        GatewayErrorHandler.logClientDisconnect(exchange, bodyError == null ? "cancelled" : bodyError.getClass().getSimpleName());
    }

    private static boolean hasBody(final HttpHeaders headers) {
        return headers.getContentLength() > 0 || headers.containsKey(HttpHeaders.TRANSFER_ENCODING);
    }

    /* 취소를 다른 스레드로 넘기는 UpstreamCancelFilter 바깥에 둔다. 그래야 취소와 본문의 신호가 같은 스레드에서 차례로 온다.
       연결을 지키는 필터(UpstreamConnectionGuardFilter)와 NettyWriteResponseFilter 사이에도 들지 않는다 */
    @Override
    public int getOrder() {
        return Ordered.HIGHEST_PRECEDENCE + 2;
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
