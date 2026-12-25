package com.zemnnni.gateway.filter;

import io.netty.channel.embedded.EmbeddedChannel;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import reactor.netty.Connection;
import reactor.netty.ConnectionObserver;
import reactor.netty.channel.ChannelOperations;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamRequestHandleTest
 * @작성일 : 2026-12-25
 * @설명 : 뒤 서비스 연결이 취소·오류 때 어느 순서로 와도 닫히고, 정상으로 끝났거나 다른 요청으로 넘어간 연결은 닫히지 않는지 검증 (T-80b)
 */
class UpstreamRequestHandleTest {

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
    @DisplayName("맡은 연결이 없을 때의 취소는 아무 일도 하지 않는다")
    void abortWithoutConnectionDoesNothing() {
        UpstreamRequestHandle handle = new UpstreamRequestHandle();

        handle.abort();
        handle.release();

        assertThat(handle).isNotNull();
    }
}
