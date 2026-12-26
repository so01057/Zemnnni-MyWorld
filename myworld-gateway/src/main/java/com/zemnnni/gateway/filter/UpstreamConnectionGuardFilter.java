package com.zemnnni.gateway.filter;

import io.netty.channel.Channel;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.cloud.gateway.filter.NettyWriteResponseFilter;
import org.springframework.cloud.gateway.support.ServerWebExchangeUtils;
import org.springframework.core.Ordered;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import org.springframework.web.server.ServerWebExchangeDecorator;
import reactor.core.publisher.Mono;
import reactor.netty.Connection;
import reactor.netty.NettyInbound;
import reactor.netty.NettyOutbound;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamConnectionGuardFilter
 * @작성일 : 2026-12-26
 * @설명 : 끊긴 요청의 연결 정리(T-88). Spring Cloud Gateway의 NettyWriteResponseFilter가 exchange에서 꺼내 닫는 뒤 서비스 연결을,
 *        아직 그 요청의 것일 때만 닫히는 연결로 바꿔 건넨다. 검사와 닫기는 UpstreamRequestHandle과 같은 방법을 쓴다.
 *        응답은 보내지 못한 본문 조각을 놓아 주는 UnsentBodyReleasingResponse로 감싼다.
 */
@Component
public class UpstreamConnectionGuardFilter implements GlobalFilter, Ordered {

    @Override
    public Mono<Void> filter(final ServerWebExchange exchange, final GatewayFilterChain chain) {
        return chain.filter(new GuardedExchange(exchange));
    }

    /* NettyWriteResponseFilter 바로 바깥. 그 필터가 이 exchange를 그대로 받아야 하므로 사이에 exchange를 바꾸는 필터를 두지 않는다 */
    @Override
    public int getOrder() {
        return NettyWriteResponseFilter.WRITE_RESPONSE_FILTER_ORDER - 1;
    }

    private static final class GuardedExchange extends ServerWebExchangeDecorator {

        private final ServerHttpResponse response;

        private GuardedExchange(final ServerWebExchange delegate) {
            super(delegate);
            this.response = new UnsentBodyReleasingResponse(delegate.getResponse());
        }

        @Override
        public ServerHttpResponse getResponse() {
            return response;
        }

        @Override
        @SuppressWarnings("unchecked")
        public <T> T getAttribute(final String name) {
            Object value = getAttributes().get(name);
            if (ServerWebExchangeUtils.CLIENT_RESPONSE_CONN_ATTR.equals(name) && value instanceof Connection operations) {
                return (T) new GuardedConnection(operations, operations.channel());
            }
            return (T) value;
        }
    }

    /* 닫기만 주인 검사를 거치고 나머지는 원래 연결이 한다 */
    private record GuardedConnection(Connection operations, Channel channel) implements Connection {

        @Override
        public NettyInbound inbound() {
            return operations.inbound();
        }

        @Override
        public NettyOutbound outbound() {
            return operations.outbound();
        }

        @Override
        public void dispose() {
            UpstreamRequestHandle.closeIfOwned(operations, channel);
        }
    }
}
