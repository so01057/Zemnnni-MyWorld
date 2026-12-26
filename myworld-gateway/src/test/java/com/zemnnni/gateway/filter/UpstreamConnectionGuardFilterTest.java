package com.zemnnni.gateway.filter;

import io.netty.channel.embedded.EmbeddedChannel;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.NettyWriteResponseFilter;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.publisher.Mono;
import reactor.netty.Connection;
import reactor.netty.ConnectionObserver;
import reactor.netty.channel.ChannelOperations;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.springframework.cloud.gateway.support.ServerWebExchangeUtils.CLIENT_RESPONSE_CONN_ATTR;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamConnectionGuardFilterTest
 * @작성일 : 2026-12-26
 * @설명 : 끊긴 요청의 연결 정리가 그 요청의 연결에만 닿는지 검증 (T-88)
 */
class UpstreamConnectionGuardFilterTest {

    private final EmbeddedChannel channel = new EmbeddedChannel();
    private final MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/notify/x").build());

    @BeforeEach
    void putConnection() {
        exchange.getAttributes().put(CLIENT_RESPONSE_CONN_ATTR, boundOperations());
    }

    @Test
    @DisplayName("정리하는 요청의 연결은 닫는다")
    void closesTheConnectionOfTheFailedRequest() {
        failThroughWriteResponseFilter();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isFalse();
    }

    @Test
    @DisplayName("다른 요청의 연결은 닫지 않는다")
    void keepsTheConnectionOfAnotherRequest() {
        failThroughWriteResponseFilter();
        ChannelOperations<?, ?> next = boundOperations();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
        assertThat(ChannelOperations.get(channel)).isSameAs(next);
    }

    @Test
    @DisplayName("다른 속성과 원래 exchange의 연결은 그대로다")
    void leavesOtherAttributesUntouched() {
        exchange.getAttributes().put("other", "value");
        Object original = exchange.getAttribute(CLIENT_RESPONSE_CONN_ATTR);

        new UpstreamConnectionGuardFilter().filter(exchange, guarded -> {
            assertThat(guarded.<String>getAttribute("other")).isEqualTo("value");
            assertThat(guarded.<Object>getAttribute("none")).isNull();
            assertThat(guarded.getAttributes()).isSameAs(exchange.getAttributes());
            return Mono.empty();
        }).block();

        assertThat(exchange.<Object>getAttribute(CLIENT_RESPONSE_CONN_ATTR)).isSameAs(original);
    }

    /* 실제 NettyWriteResponseFilter의 정리를 부른다 */
    private void failThroughWriteResponseFilter() {
        GatewayFilterChain failing = inner -> Mono.error(new IllegalStateException("failed"));
        NettyWriteResponseFilter writeResponse = new NettyWriteResponseFilter(List.of());

        assertThatThrownBy(() -> new UpstreamConnectionGuardFilter()
                .filter(exchange, guarded -> writeResponse.filter(guarded, failing)).block())
                .isInstanceOf(IllegalStateException.class);
    }

    private ChannelOperations<?, ?> boundOperations() {
        ChannelOperations<?, ?> operations = new ChannelOperations<>(Connection.from(channel), ConnectionObserver.emptyListener());
        operations.bind();
        return operations;
    }
}
