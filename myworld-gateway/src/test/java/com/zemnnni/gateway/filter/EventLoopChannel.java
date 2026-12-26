package com.zemnnni.gateway.filter;

import io.netty.channel.Channel;
import io.netty.channel.DefaultEventLoopGroup;
import io.netty.channel.local.LocalChannel;
import reactor.netty.Connection;
import reactor.netty.ConnectionObserver;
import reactor.netty.channel.ChannelOperations;

import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * @작성자 : zemnnni
 * @파일명 : EventLoopChannel
 * @작성일 : 2026-12-26
 * @설명 : 자기 이벤트 루프 스레드를 가진 채널. 테스트가 그 루프를 붙잡아 두고 일의 순서를 정할 수 있다 (T-88)
 */
final class EventLoopChannel implements AutoCloseable {

    private final DefaultEventLoopGroup group = new DefaultEventLoopGroup(1);
    private final Channel channel = new LocalChannel();
    private final CountDownLatch resumed = new CountDownLatch(1);

    EventLoopChannel() {
        group.register(channel).syncUninterruptibly();
    }

    Channel channel() {
        return channel;
    }

    ChannelOperations<?, ?> boundOperations() {
        ChannelOperations<?, ?> operations = new ChannelOperations<>(Connection.from(channel), ConnectionObserver.emptyListener());
        operations.bind();
        return operations;
    }

    /* resume을 부를 때까지 이벤트 루프를 붙잡는다 */
    void hold() {
        channel.eventLoop().execute(() -> {
            try {
                if (!resumed.await(10, TimeUnit.SECONDS)) {
                    throw new IllegalStateException("resume was not called");
                }
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        });
    }

    void resume() {
        resumed.countDown();
    }


    @Override
    public void close() {
        resume();
        group.shutdownGracefully(0, 1, TimeUnit.SECONDS);
    }
}
