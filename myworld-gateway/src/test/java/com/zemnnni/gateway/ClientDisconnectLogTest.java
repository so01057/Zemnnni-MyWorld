package com.zemnnni.gateway;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.AppenderBase;
import com.zemnnni.common.util.JwtUtils;
import com.zemnnni.gateway.filter.GatewayErrorHandler;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import org.slf4j.LoggerFactory;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.data.redis.core.ReactiveValueOperations;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import reactor.core.publisher.Mono;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.SocketException;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.mock;

/**
 * @작성자 : zemnnni
 * @파일명 : ClientDisconnectLogTest
 * @작성일 : 2026-12-26
 * @설명 : 게이트웨이를 실제로 띄워, 사용자가 올리다 끊은 요청은 ERROR 없이 INFO 한 줄로, 뒤 서비스가 끊은 요청은 ERROR로 남는지 검증 (T-119)
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
class ClientDisconnectLogTest {

    private static final String USER = "01KQZ4V8T9W2X3Y4Z5A6B7C8D9";
    private static final int WAIT_SECONDS = 10;
    private static final BlockingQueue<Socket> UPSTREAMS = new LinkedBlockingQueue<>();
    private static final ServerSocket SERVICE_STUB = openStub();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("NOTIFY_SERVICE_URL", () -> "http://localhost:" + SERVICE_STUB.getLocalPort());
    }

    @AfterAll
    static void stopStub() throws IOException {
        SERVICE_STUB.close();
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    private final BlockingQueue<ILoggingEvent> handled = new LinkedBlockingQueue<>();
    private final BlockingQueue<ILoggingEvent> errors = new LinkedBlockingQueue<>();

    /* 모든 로거의 ERROR와, 오류 처리기가 남긴 줄을 모은다 */
    private final AppenderBase<ILoggingEvent> appender = new AppenderBase<>() {
        @Override
        protected void append(final ILoggingEvent event) {
            if (event.getLevel() == Level.ERROR) {
                errors.add(event);
            }
            if (event.getLoggerName().equals(GatewayErrorHandler.class.getName())) {
                handled.add(event);
            }
        }
    };

    @BeforeEach
    void setUp() {
        @SuppressWarnings("unchecked")
        ReactiveValueOperations<String, String> values = mock(ReactiveValueOperations.class);
        given(reactiveStringRedisTemplate.opsForValue()).willReturn(values);
        given(values.get(anyString())).willReturn(Mono.empty());
        UPSTREAMS.clear();
        appender.start();
        rootLogger().addAppender(appender);
    }

    @AfterEach
    void detachLogs() {
        rootLogger().detachAppender(appender);
    }

    @ParameterizedTest(name = "chunked={0}, reset={1}")
    @CsvSource({"false,false", "false,true", "true,false", "true,true"})
    @DisplayName("사용자가 올리다 끊은 요청은 ERROR 없이 INFO 한 줄을 남긴다")
    void clientDisconnectIsNotAnError(final boolean chunked, final boolean reset) throws Exception {
        try (Socket client = startUpload(chunked); Socket upstream = acceptedByStub()) {
            close(client, reset);

            ILoggingEvent event = handled.poll(WAIT_SECONDS, TimeUnit.SECONDS);
            assertThat(event).isNotNull();
            assertThat(event.getLevel()).isEqualTo(Level.INFO);
            assertThat(event.getFormattedMessage()).contains("사용자가 끊은 요청 path=/api/v1/notify/upload");
            /* 게이트웨이가 뒤 서비스 연결까지 닫은 뒤에 본다 */
            drain(upstream);
        }
        assertThat(errors).isEmpty();
    }

    @ParameterizedTest(name = "reset={0}")
    @ValueSource(booleans = {false, true})
    @DisplayName("뒤 서비스가 끊은 요청은 ERROR를 남기고 사용자는 500을 받는다")
    void upstreamDisconnectStaysAnError(final boolean reset) throws Exception {
        try (Socket client = startUpload(false)) {
            close(acceptedByStub(), reset);

            ILoggingEvent event = handled.poll(WAIT_SECONDS, TimeUnit.SECONDS);
            assertThat(event).isNotNull();
            assertThat(event.getLevel()).isEqualTo(Level.ERROR);
            assertThat(event.getFormattedMessage()).contains("서버 오류 status=500 path=/api/v1/notify/upload");
            assertThat(new String(client.getInputStream().readNBytes(12), StandardCharsets.US_ASCII)).isEqualTo("HTTP/1.1 500");
        }
    }

    /* 본문의 앞부분만 보내고 멈춘 업로드 */
    private Socket startUpload(final boolean chunked) throws IOException {
        Socket client = new Socket("localhost", port);
        client.setSoTimeout(WAIT_SECONDS * 1000);
        String length = chunked ? "Transfer-Encoding: chunked\r\n\r\n10000\r\n" : "Content-Length: 50000000\r\n\r\n";
        client.getOutputStream().write(("POST /api/v1/notify/upload HTTP/1.1\r\n"
                + "Host: localhost:" + port + "\r\n"
                + "Authorization: Bearer " + JwtUtils.generateToken(USER, "USER") + "\r\n"
                + length).getBytes(StandardCharsets.US_ASCII));
        client.getOutputStream().write(new byte[1024]);
        return client;
    }

    /* 게이트웨이가 뒤 서비스로 연 연결. 요청의 첫 바이트가 온 뒤에 돌려준다 */
    private static Socket acceptedByStub() throws Exception {
        Socket upstream = UPSTREAMS.poll(WAIT_SECONDS, TimeUnit.SECONDS);
        assertThat(upstream).isNotNull();
        upstream.setSoTimeout(WAIT_SECONDS * 1000);
        assertThat(upstream.getInputStream().read()).isNotNegative();
        return upstream;
    }

    private static void close(final Socket socket, final boolean reset) throws IOException {
        if (reset) {
            socket.setSoLinger(true, 0);
        }
        socket.close();
    }

    private static void drain(final Socket upstream) {
        try {
            upstream.getInputStream().transferTo(OutputStream.nullOutputStream());
        } catch (SocketTimeoutException e) {
            throw new AssertionError("게이트웨이가 뒤 서비스 연결을 닫지 않음", e);
        } catch (IOException e) {
            assertThat(e).isInstanceOf(SocketException.class);
        }
    }

    private static Logger rootLogger() {
        return (Logger) LoggerFactory.getLogger(Logger.ROOT_LOGGER_NAME);
    }

    /* 가짜 서비스: 받은 연결을 시험에 넘기기만 한다 */
    private static ServerSocket openStub() {
        try {
            ServerSocket stub = new ServerSocket(0, 50, InetAddress.getLoopbackAddress());
            Thread acceptor = new Thread(() -> acceptUntilClosed(stub), "service-stub");
            acceptor.setDaemon(true);
            acceptor.start();
            return stub;
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void acceptUntilClosed(final ServerSocket stub) {
        while (!stub.isClosed()) {
            try {
                UPSTREAMS.add(stub.accept());
            } catch (IOException e) {
                /* 시험이 끝나 소켓을 닫은 때다 */
                return;
            }
        }
    }
}
