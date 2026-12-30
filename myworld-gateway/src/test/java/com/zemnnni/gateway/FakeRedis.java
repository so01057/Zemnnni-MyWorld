package com.zemnnni.gateway;

import java.io.BufferedInputStream;
import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;

/**
 * @작성자 : zemnnni
 * @파일명 : FakeRedis
 * @작성일 : 2026-12-27
 * @설명 : 게이트웨이가 쓰는 만큼(연결 인사, PING, GET, SET)만 답하는 가짜 Redis. 멈춤(연결은 받고 답하지 않음), 꺼짐(연결 거절), 느림을 흉내 낸다.
 *        같은 포트로 다시 켤 수 있다.
 */
final class FakeRedis {

    private final int port;
    private final Map<String, String> values = new ConcurrentHashMap<>();
    private final Set<Socket> connections = ConcurrentHashMap.newKeySet();
    private final Map<String, String> expirySeconds = new ConcurrentHashMap<>();
    private final AtomicInteger sets = new AtomicInteger();
    private final AtomicInteger gets = new AtomicInteger();
    private final Object pauseLock = new Object();
    private ServerSocket server;
    private boolean paused;
    private volatile long delayMs;
    private volatile boolean refusingSets;

    FakeRedis() {
        try (ServerSocket probe = new ServerSocket(0, 1, InetAddress.getLoopbackAddress())) {
            port = probe.getLocalPort();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    int port() {
        return port;
    }

    /* 받은 GET의 수. 멈춘 동안 들어온 것은 풀린 뒤에 센다 */
    int gets() {
        return gets.get();
    }

    void put(final String key, final String value) {
        values.put(key, value);
    }

    String value(final String key) {
        return values.get(key);
    }

    void remove(final String key) {
        values.remove(key);
    }

    /* 받은 SET의 수. 거절한 것도 센다 */
    int sets() {
        return sets.get();
    }

    /* SET에 함께 온 EX 값(초). 없으면 null */
    String expirySeconds(final String key) {
        return expirySeconds.get(key);
    }

    void refuseSets(final boolean refuse) {
        refusingSets = refuse;
    }

    void delay(final long millis) {
        delayMs = millis;
    }

    synchronized void start() {
        if (server != null) {
            return;
        }
        try {
            server = new ServerSocket();
            server.setReuseAddress(true);
            server.bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), port), 200);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        ServerSocket current = server;
        Thread.ofVirtual().start(() -> accept(current));
    }

    synchronized void stop() {
        if (server == null) {
            return;
        }
        closeQuietly(server);
        server = null;
        connections.forEach(FakeRedis::closeQuietly);
        connections.clear();
    }

    void pause() {
        synchronized (pauseLock) {
            paused = true;
        }
    }

    void resume() {
        synchronized (pauseLock) {
            paused = false;
            pauseLock.notifyAll();
        }
    }

    private void accept(final ServerSocket current) {
        while (!current.isClosed()) {
            try {
                Socket socket = current.accept();
                connections.add(socket);
                Thread.ofPlatform().daemon().start(() -> serve(socket));
            } catch (IOException e) {
                closeQuietly(current);
            }
        }
    }

    private void serve(final Socket socket) {
        try (socket) {
            InputStream in = new BufferedInputStream(socket.getInputStream());
            while (true) {
                String[] command = read(in);
                awaitResume();
                if (delayMs > 0) {
                    Thread.sleep(delayMs);
                }
                socket.getOutputStream().write(reply(command).getBytes(StandardCharsets.UTF_8));
            }
        } catch (IOException e) {
            connections.remove(socket);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private void awaitResume() throws InterruptedException {
        synchronized (pauseLock) {
            while (paused) {
                pauseLock.wait();
            }
        }
    }

    private String reply(final String[] command) {
        return switch (command[0].toUpperCase()) {
            case "HELLO" -> "-ERR unknown command 'HELLO'\r\n";
            case "PING" -> "+PONG\r\n";
            case "GET" -> {
                gets.incrementAndGet();
                String value = values.get(command[1]);
                yield value == null ? "$-1\r\n" : "$" + value.length() + "\r\n" + value + "\r\n";
            }
            case "SET" -> {
                sets.incrementAndGet();
                if (refusingSets) {
                    yield "-ERR refused\r\n";
                }
                values.put(command[1], command[2]);
                if (command.length > 4 && "EX".equalsIgnoreCase(command[3])) {
                    expirySeconds.put(command[1], command[4]);
                }
                yield "+OK\r\n";
            }
            default -> "+OK\r\n";
        };
    }

    private static String[] read(final InputStream in) throws IOException {
        String[] parts = new String[Integer.parseInt(line(in).substring(1))];
        for (int i = 0; i < parts.length; i++) {
            int length = Integer.parseInt(line(in).substring(1));
            parts[i] = new String(in.readNBytes(length), StandardCharsets.UTF_8);
            in.skipNBytes(2);
        }
        return parts;
    }

    private static String line(final InputStream in) throws IOException {
        ByteArrayOutputStream line = new ByteArrayOutputStream();
        for (int next = in.read(); next != '\r'; next = in.read()) {
            if (next < 0) {
                throw new EOFException();
            }
            line.write(next);
        }
        in.skipNBytes(1);
        return line.toString(StandardCharsets.UTF_8);
    }

    private static void closeQuietly(final AutoCloseable closeable) {
        try {
            closeable.close();
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }
}
