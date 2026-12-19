package com.myworld.yuunnmy.desktop;

import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicInteger;

/**
 * @작성자 : zemnnni
 * @파일명 : FakeNaverServer
 * @작성일 : 2026-12-19
 * @설명 : 127.0.0.1 에만 뜨는 가짜 로그인·글쓰기 서버. 글쓰기 창은 네이버처럼 iframe 안에 에디터를 둔다. 임시저장·발행 클릭 수를 센다.
 */
class FakeNaverServer implements AutoCloseable {

    static final String LOGIN_COOKIE = "FAKE_LOGIN";

    final AtomicInteger saved = new AtomicInteger();
    final AtomicInteger published = new AtomicInteger();
    private final HttpServer server;

    FakeNaverServer() throws IOException {
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/login", ex -> {
            ex.getResponseHeaders().add("Set-Cookie", LOGIN_COOKIE + "=yes; Path=/");
            send(ex, "<!doctype html><meta charset=utf-8><p>가짜 로그인 완료</p>");
        });
        server.createContext("/write", ex -> send(ex,
                "<!doctype html><meta charset=utf-8><title>글쓰기</title>"
                        + "<iframe id=mainFrame src=/editor style='width:100%;height:960px;border:0'></iframe>"));
        server.createContext("/editor", ex -> {
            try (InputStream in = FakeNaverServer.class.getResourceAsStream("/fake-editor.html")) {
                send(ex, new String(in.readAllBytes(), StandardCharsets.UTF_8));
            }
        });
        server.createContext("/saved", ex -> {
            saved.incrementAndGet();
            send(ex, "ok");
        });
        server.createContext("/published", ex -> {
            published.incrementAndGet();
            send(ex, "ok");
        });
        server.start();
    }

    String base() {
        return "http://127.0.0.1:" + server.getAddress().getPort();
    }

    private static void send(HttpExchange ex, String body) throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        ex.getResponseHeaders().add("Content-Type", "text/html; charset=utf-8");
        ex.sendResponseHeaders(200, bytes.length);
        try (OutputStream out = ex.getResponseBody()) {
            out.write(bytes);
        }
    }

    @Override
    public void close() {
        server.stop(0);
    }
}
