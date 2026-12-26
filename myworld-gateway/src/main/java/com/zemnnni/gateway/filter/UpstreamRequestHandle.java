package com.zemnnni.gateway.filter;

import io.netty.channel.Channel;
import reactor.netty.Connection;
import reactor.netty.channel.ChannelOperations;

import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicReference;

/**
 * @작성자 : zemnnni
 * @파일명 : UpstreamRequestHandle
 * @작성일 : 2026-12-25
 * @설명 : 요청 하나가 뒤 서비스로 연 연결을 들고 있다가, 그 요청이 취소되거나 오류로 끝나면 연결을 닫는다. 취소가 연결보다 먼저 와도,
 *        연결이 취소보다 먼저 와도 닫힌다(양쪽이 서로의 상태를 한 번씩 본다). 정상으로 끝난 요청의 연결은 닫지 않는다.
 */
final class UpstreamRequestHandle {

    private final AtomicReference<Upstream> connection = new AtomicReference<>();
    private volatile boolean aborted;

    /* 뒤 서비스로 요청을 보내기 직전에 그 연결을 맡긴다. 이미 취소된 요청이면 바로 닫는다 */
    void attach(final Connection operations) {
        Upstream upstream = new Upstream(operations, operations.channel());
        connection.set(upstream);
        if (aborted) {
            close(upstream);
        }
    }

    /* 요청이 취소되거나 오류로 끝났을 때 부른다. 맡은 연결이 있으면 닫고, 없으면 뒤에 오는 attach가 닫는다 */
    void abort() {
        aborted = true;
        close(connection.get());
    }

    /*
     * 요청의 취소를 맡은 연결의 이벤트 루프에서 전한다. 연결을 요청에서 떼는 일과 같은 스레드라 서로 끼어들지 않는다.
     * 맡은 연결이 없으면 바로 전하고, 뒤에 오는 attach가 닫는다
     */
    void cancel(final Runnable cancellation) {
        aborted = true;
        Upstream upstream = connection.get();
        if (upstream == null) {
            cancellation.run();
        } else {
            runOnEventLoop(upstream.channel(), cancellation);
        }
    }

    /* 요청이 정상으로 끝났을 때 부른다. 연결은 풀로 돌아가 다른 요청이 쓰므로 놓기만 한다 */
    void release() {
        connection.set(null);
    }

    private void close(final Upstream upstream) {
        if (upstream != null && connection.compareAndSet(upstream, null)) {
            closeIfOwned(upstream.operations(), upstream.channel());
        }
    }

    /*
     * 그 요청이 아직 쓰고 있는 연결일 때만 닫는다(응답이 끝나 풀로 돌아간 연결은 다른 요청의 것일 수 있다).
     * 연결을 요청에서 떼고 다른 요청에 묶는 일은 그 채널의 이벤트 루프에서만 일어나므로, 검사와 닫기도 같은 이벤트 루프의
     * 한 작업으로 해서 그 사이에 연결의 주인이 바뀌지 않게 한다.
     * 이미 연결에서 떨어진 요청은 dispose가 연결에 닿지 않고 읽지 않은 응답 조각만 놓아 준다
     */
    static void closeIfOwned(final Connection operations, final Channel channel) {
        if (!channel.isRegistered()) {
            operations.dispose();
            return;
        }
        try {
            channel.eventLoop().execute(() -> {
                if (ChannelOperations.get(channel) == operations || operations.channel() != channel) {
                    operations.dispose();
                }
            });
        } catch (RejectedExecutionException e) {
            /* 이벤트 루프가 내려가는 중이면 채널도 함께 닫히므로 직접 닫는다 */
            channel.close();
        }
    }

    /* 그 채널의 이벤트 루프에서 돌린다. 채널이 이미 이벤트 루프를 떠났으면 다른 요청이 쓸 수 없으므로 바로 돌린다 */
    private static void runOnEventLoop(final Channel channel, final Runnable task) {
        if (!channel.isRegistered() || channel.eventLoop().inEventLoop()) {
            task.run();
            return;
        }
        try {
            channel.eventLoop().execute(task);
        } catch (RejectedExecutionException e) {
            /* 이벤트 루프가 내려가는 중이면 새로 묶이는 요청도 없다 */
            task.run();
        }
    }

    /* 요청과 그 채널. 응답이 끝난 요청은 자기 채널을 더 알려 주지 않으므로 맡길 때 함께 적어 둔다 */
    private record Upstream(Connection operations, Channel channel) {
    }
}
