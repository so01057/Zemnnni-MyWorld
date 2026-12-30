package com.zemnnni.auth.support;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : StallingRelay
 * @작성일 : 2026-12-30
 * @설명 : 이 PC의 서버 앞에 서서, 정한 글이 든 요청이 오면 거기서부터 붙들어 두었다가 나중에 보내는 중계기.
 *        보내는 쪽이 기다리기를 그만둔 뒤에 서버에 닿는 요청을 만든다.
 */
public final class StallingRelay implements AutoCloseable {

    private static final long WAIT_SECONDS = 20;

    private final ServerSocket server;
    private final int targetPort;
    private final Pattern stallOn;
    private final CountDownLatch stalled = new CountDownLatch(1);
    private final CountDownLatch released = new CountDownLatch(1);
    private final CountDownLatch answered = new CountDownLatch(1);
    private volatile boolean forwarded;

    public StallingRelay(final int targetPort, final Pattern stallOn) throws IOException {
        this.server = new ServerSocket(0, 50, InetAddress.getLoopbackAddress());
        this.targetPort = targetPort;
        this.stallOn = stallOn;
        start(this::accept);
    }

    public int port() {
        return server.getLocalPort();
    }

    /* 붙들 요청이 올 때까지 기다린다 */
    public void awaitStalled() throws InterruptedException {
        await(stalled, "붙들 요청이 오지 않음");
    }

    /* 붙들어 둔 요청을 보내고 서버가 답할 때까지 기다린다 */
    public void release() throws InterruptedException {
        released.countDown();
        await(answered, "늦게 보낸 요청에 서버가 답하지 않음");
    }

    @Override
    public void close() throws IOException {
        released.countDown();
        server.close();
    }

    private static void await(final CountDownLatch latch, final String problem) throws InterruptedException {
        if (!latch.await(WAIT_SECONDS, TimeUnit.SECONDS)) {
            throw new IllegalStateException(problem);
        }
    }

    private void accept() throws IOException {
        while (!server.isClosed()) {
            final Socket client = server.accept();
            final Socket target = new Socket(InetAddress.getLoopbackAddress(), targetPort);
            start(() -> pump(client, target, true));
            start(() -> pump(target, client, false));
        }
    }

    private void pump(final Socket from, final Socket to, final boolean toServer) throws IOException, InterruptedException {
        try (from; to) {
            final InputStream in = from.getInputStream();
            final OutputStream out = to.getOutputStream();
            final byte[] buffer = new byte[64 * 1024];
            int read;
            while ((read = in.read(buffer)) >= 0) {
                final boolean stall = toServer && released.getCount() > 0
                        && stallOn.matcher(new String(buffer, 0, read, StandardCharsets.ISO_8859_1)).find();
                if (stall) {
                    stalled.countDown();
                    released.await();
                    forwarded = true;
                }
                if (!toServer && forwarded) {
                    answered.countDown();
                }
                out.write(buffer, 0, read);
                out.flush();
            }
        }
    }

    private interface Work {
        void run() throws IOException, InterruptedException;
    }

    /* 연결이 닫히면 그 스레드만 끝난다 */
    private static void start(final Work work) {
        final Thread thread = new Thread(() -> {
            try {
                work.run();
            } catch (IOException closed) {
                Thread.currentThread().interrupt();
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
        }, "stalling-relay");
        thread.setDaemon(true);
        thread.start();
    }
}
