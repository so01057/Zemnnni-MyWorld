package com.zemnnni.gateway.filter;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import io.netty.channel.embedded.EmbeddedChannel;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.publisher.Mono;
import reactor.netty.Connection;
import reactor.netty.ConnectionObserver;
import reactor.netty.NettyInbound;
import reactor.netty.NettyOutbound;
import reactor.netty.channel.ChannelOperations;

import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamRequestHandleTest
 * @작성일 : 2026-12-25
 * @설명 : 뒤 서비스 연결이 취소·오류 때 어느 순서로 와도 닫히고, 정상으로 끝났거나 다른 요청으로 넘어간 연결은 닫히지 않는지 검증 (T-80b)
 */
class UpstreamRequestHandleTest {

    /* 응답이 끝난 상태를 만들 수 있는 요청 */
    private static final class FinishableOperations extends ChannelOperations<NettyInbound, NettyOutbound> {

        private FinishableOperations(final EmbeddedChannel channel) {
            super(Connection.from(channel), ConnectionObserver.emptyListener());
        }

        private void receiveContent(final ByteBuf content) {
            onInboundNext(null, content);
        }

        private void finish() {
            terminate();
        }
    }

    private static ChannelOperations<?, ?> boundOperations(final EmbeddedChannel channel) {
        ChannelOperations<?, ?> operations = new ChannelOperations<>(Connection.from(channel), ConnectionObserver.emptyListener());
        operations.bind();
        return operations;
    }

    @Test
    @DisplayName("연결을 맡긴 뒤 취소되면 연결을 닫는다")
    void abortAfterAttachClosesConnection() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.attach(boundOperations(channel));
        assertThat(channel.isActive()).isTrue();
        handle.abort();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isFalse();
    }

    @Test
    @DisplayName("취소가 먼저 오고 연결이 뒤에 와도 연결을 닫는다")
    void attachAfterAbortClosesConnection() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.abort();
        handle.attach(boundOperations(channel));
        channel.runPendingTasks();

        assertThat(channel.isActive()).isFalse();
    }

    @Test
    @DisplayName("정상으로 끝난 요청의 연결은 뒤늦은 취소에도 닫지 않는다")
    void abortAfterReleaseKeepsConnection() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.attach(boundOperations(channel));
        handle.release();
        handle.abort();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
    }

    @Test
    @DisplayName("연결이 이미 다른 요청으로 넘어갔으면 닫지 않는다")
    void abortKeepsConnectionReboundToAnotherRequest() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.attach(boundOperations(channel));
        boundOperations(channel);
        handle.abort();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
    }

    @Test
    @DisplayName("닫기는 채널의 이벤트 루프에서 하고 그 전에는 연결을 닫지 않는다")
    void abortClosesOnTheChannelEventLoop() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.attach(boundOperations(channel));
        handle.abort();
        assertThat(channel.isActive()).isTrue();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isFalse();
    }

    @Test
    @DisplayName("취소한 뒤 닫기 전에 연결이 다른 요청으로 넘어가면 닫지 않는다")
    void abortKeepsConnectionReboundBeforeTheCloseRuns() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.attach(boundOperations(channel));
        handle.abort();
        ChannelOperations<?, ?> next = boundOperations(channel);
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
        assertThat(ChannelOperations.get(channel)).isSameAs(next);
    }

    @Test
    @DisplayName("취소한 뒤 닫기 전에 연결이 풀로 돌아가면 닫지 않는다")
    void abortKeepsConnectionReturnedToThePoolBeforeTheCloseRuns() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();
        Connection pooled = Connection.from(channel);

        handle.attach(boundOperations(channel));
        handle.abort();
        pooled.bind();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
    }

    @Test
    @DisplayName("끝난 요청을 정리해도 오류가 없고 채널을 닫지 않는다")
    void abortAfterTheResponseEndedKeepsTheChannel() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();
        FinishableOperations finished = new FinishableOperations(channel);
        finished.bind();

        handle.attach(finished);
        finished.finish();
        ChannelOperations<?, ?> next = boundOperations(channel);
        handle.abort();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
        assertThat(ChannelOperations.get(channel)).isSameAs(next);
    }

    @Test
    @DisplayName("끝난 요청을 정리하면 읽지 않은 응답 조각을 놓아 주고 채널은 닫지 않는다")
    void releasesUnreadContentOfTheFinishedRequest() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();
        FinishableOperations finished = new FinishableOperations(channel);
        finished.bind();
        ByteBuf unread = Unpooled.buffer().writeByte(1);

        handle.attach(finished);
        finished.receiveContent(unread);
        finished.finish();
        boundOperations(channel);
        assertThat(unread.refCnt()).isEqualTo(1);
        handle.abort();
        channel.runPendingTasks();

        assertThat(unread.refCnt()).isZero();
        assertThat(channel.isActive()).isTrue();
    }

    @Test
    @DisplayName("끝난 요청의 연결은 채널을 닫지 않는다")
    void disposingFinishedOperationsKeepsTheChannel() {
        EmbeddedChannel channel = new EmbeddedChannel();
        FinishableOperations finished = new FinishableOperations(channel);
        finished.bind();

        finished.finish();
        finished.dispose();
        channel.runPendingTasks();

        assertThat(channel.isActive()).isTrue();
    }

    @Test
    @DisplayName("맡은 연결이 없을 때의 취소는 아무 일도 하지 않는다")
    void abortWithoutConnectionDoesNothing() {
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.abort();
        handle.release();

        assertThat(handle).isNotNull();
    }

    @Test
    @DisplayName("요청의 취소는 맡은 연결의 이벤트 루프에서 전한다")
    void cancelRunsOnTheEventLoopOfTheConnection() throws Exception {
        try (EventLoopChannel loop = new EventLoopChannel()) {
            UpstreamRequestHandle handle = new UpstreamRequestHandle();
            CompletableFuture<Boolean> inEventLoop = new CompletableFuture<>();
            handle.attach(loop.boundOperations());

            loop.hold();
            handle.cancel(() -> inEventLoop.complete(loop.channel().eventLoop().inEventLoop()));
            assertThat(inEventLoop).isNotDone();
            loop.resume();

            assertThat(inEventLoop.get(5, TimeUnit.SECONDS)).isTrue();
        }
    }

    @Test
    @DisplayName("맡은 연결이 없으면 취소를 바로 전하고 뒤에 온 연결을 닫는다")
    void cancelWithoutConnectionRunsAtOnce() {
        EmbeddedChannel channel = new EmbeddedChannel();
        UpstreamRequestHandle handle = new UpstreamRequestHandle();
        AtomicBoolean cancelled = new AtomicBoolean();

        handle.cancel(() -> cancelled.set(true));
        assertThat(cancelled).isTrue();
        handle.attach(boundOperations(channel));
        channel.runPendingTasks();

        assertThat(channel.isActive()).isFalse();
    }

    @Test
    @DisplayName("필터는 요청의 취소를 뒤 서비스 연결의 이벤트 루프에서 안쪽으로 전한다")
    void filterForwardsCancellationOnTheEventLoop() throws Exception {
        try (EventLoopChannel loop = new EventLoopChannel()) {
            CompletableFuture<Boolean> inEventLoop = new CompletableFuture<>();
            MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/notify/x").build());
            GatewayFilterChain chain = inner -> Mono.deferContextual(context -> {
                context.<UpstreamRequestHandle>get(UpstreamRequestHandle.class.getName()).attach(loop.boundOperations());
                return Mono.<Void>never().doOnCancel(() -> inEventLoop.complete(loop.channel().eventLoop().inEventLoop()));
            });

            new UpstreamCancelFilter().filter(exchange, chain).subscribe().dispose();

            assertThat(inEventLoop.get(5, TimeUnit.SECONDS)).isTrue();
        }
    }
}
