package com.zemnnni.gateway;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.AppenderBase;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.slf4j.LoggerFactory;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.web.reactive.resource.PathResourceResolver;
import org.springframework.web.reactive.resource.ResourceHandlerUtils;
import org.springframework.web.server.adapter.HttpWebHandlerAdapter;

import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : FrameworkLogTest
 * @작성일 : 2026-12-26
 * @설명 : 게이트웨이를 띄워, 프레임워크가 남기는 경고·오류 줄에서 쿼리와 헤더 값을 가리고 줄 자체와 예외 종류는 남기는지 검증
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT)
@ExtendWith(OutputCaptureExtension.class)
class FrameworkLogTest {

    private static final ServerSocket SERVICE_STUB = openStub();

    @DynamicPropertySource
    static void properties(final DynamicPropertyRegistry registry) {
        registry.add("AUTH_SERVICE_URL", () -> "http://localhost:" + SERVICE_STUB.getLocalPort());
    }

    @MockBean
    private ReactiveStringRedisTemplate reactiveStringRedisTemplate;

    @LocalServerPort
    private int port;

    /* 실행 때마다 새로 만드는 지어낸 값 */
    private final String madeUp = UUID.randomUUID().toString().replace("-", "");
    private final List<ILoggingEvent> events = new CopyOnWriteArrayList<>();
    private final AppenderBase<ILoggingEvent> appender = new AppenderBase<>() {
        @Override
        protected void append(final ILoggingEvent event) {
            if (event.getLevel().isGreaterOrEqual(Level.WARN)) {
                events.add(event);
            }
        }
    };

    @BeforeEach
    void setUp() {
        appender.start();
        rootLogger().addAppender(appender);
    }

    @AfterEach
    void detachLogs() {
        rootLogger().detachAppender(appender);
    }

    @Test
    @DisplayName("해석하지 못한 요청의 응답은 그대로 431이고, 경고 한 줄에 예외 종류만 남긴다")
    void redactsUndecodableRequest(final CapturedOutput output) throws Exception {
        String response = send("GET /" + madeUp + "?v=" + madeUp + " HTTP/1.1\r\nHost: localhost\r\nX-Made-Up: " + madeUp
                + "\r\nX-Long: " + "a".repeat(20_000) + "\r\n\r\n");

        assertThat(response).startsWith("HTTP/1.1 431");
        ILoggingEvent event = onlyEvent();
        assertThat(event.getLevel()).isEqualTo(Level.WARN);
        assertThat(event.getFormattedMessage()).contains("Decoding failed").contains("TooLongHttpHeaderException");
        assertThat(output.getAll()).doesNotContain(madeUp);
    }

    @Test
    @DisplayName("응답이 시작된 뒤의 오류 로그에서 쿼리를 가린다: 메서드, 가린 경로, 예외 종류만 한 줄 남는다")
    void redactsQueryAfterResponseStarted(final CapturedOutput output) throws Exception {
        String response = send("GET /api/v1/users/icon-files/" + madeUp + "?v=" + madeUp + " HTTP/1.1\r\nHost: localhost\r\n\r\n");

        assertThat(response).startsWith("HTTP/1.1 200").endsWith("part");
        List<ILoggingEvent> errors = events.stream()
                .filter(event -> event.getLevel() == Level.ERROR && event.getLoggerName().equals(HttpWebHandlerAdapter.class.getName())).toList();
        assertThat(errors).hasSize(1);
        assertThat(errors.get(0).getFormattedMessage())
                .contains("method=GET path=/api/v1/users/icon-files/{redacted} committed=200 reason=")
                .contains("PrematureCloseException");
        assertThat(output.getAll()).doesNotContain(madeUp);
    }

    @ParameterizedTest(name = "{0}")
    @CsvSource({"/meta-inf/, meta-inf/{redacted}/{redacted}, WEB-INF",
            "/x/%2e%2e/%2e%2e/, ../{redacted}/a, cleanPath",
            "/url:/, url:/{redacted}/{redacted}, url:"})
    @DisplayName("자원 처리 로그도 같은 규칙으로 가린다: 응답은 그대로 404이고, 같은 로거에 WARN 한 줄이 남는다")
    void redactsResourcePath(final String prefix, final String path, final String reason, final CapturedOutput output) throws Exception {
        String response = send("GET " + prefix + madeUp + "/a%3Fv=" + madeUp + " HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n");

        assertThat(response).startsWith("HTTP/1.1 404");
        List<ILoggingEvent> warnings = events.stream()
                .filter(event -> event.getLoggerName().equals(ResourceHandlerUtils.class.getName())).toList();
        assertThat(warnings).hasSize(1);
        assertThat(warnings.get(0).getLevel()).isEqualTo(Level.WARN);
        assertThat(warnings.get(0).getFormattedMessage())
                .startsWith("[FrameworkLogRedactor] 자원 처리 경고 path=").contains(path).contains(reason);
        assertThat(output.getAll()).doesNotContain(madeUp);
    }

    @Test
    @DisplayName("정해 둔 자리 밖의 자원 경고와 모양을 모르는 자원 경고도 값을 가리고 줄은 남긴다")
    void redactsOtherResourceWarnings() {
        LoggerFactory.getLogger(PathResourceResolver.class).warn("\"Resource path \"a/" + madeUp
                + "\" was successfully resolved but resource \"file [/srv/" + madeUp + "]\" is neither under the current location\"");
        LoggerFactory.getLogger(ResourceHandlerUtils.class).warn("something new " + madeUp);

        assertThat(events).extracting(ILoggingEvent::getLoggerName)
                .containsExactly(PathResourceResolver.class.getName(), ResourceHandlerUtils.class.getName());
        assertThat(events).extracting(ILoggingEvent::getFormattedMessage).containsExactly(
                "[FrameworkLogRedactor] 자원 처리 경고 path=a/{redacted} reason=Resource outside allowed locations",
                "[FrameworkLogRedactor] 자원 처리 경고 reason=-");
    }

    /* 연결이 닫힐 때까지 받은 것 */
    private String send(final String request) throws IOException {
        try (Socket client = new Socket("localhost", port)) {
            client.setSoTimeout(10_000);
            client.getOutputStream().write(request.getBytes(StandardCharsets.US_ASCII));
            return new String(client.getInputStream().readAllBytes(), StandardCharsets.US_ASCII);
        }
    }

    private ILoggingEvent onlyEvent() {
        assertThat(events).hasSize(1);
        return events.get(0);
    }

    private static Logger rootLogger() {
        return (Logger) LoggerFactory.getLogger(Logger.ROOT_LOGGER_NAME);
    }

    /* 가짜 서비스: 본문 100바이트를 약속하고 4바이트만 보낸 뒤 끊는다 */
    private static ServerSocket openStub() {
        try {
            ServerSocket stub = new ServerSocket(0, 50, InetAddress.getLoopbackAddress());
            Thread acceptor = new Thread(() -> answerUntilClosed(stub), "service-stub");
            acceptor.setDaemon(true);
            acceptor.start();
            return stub;
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void answerUntilClosed(final ServerSocket stub) {
        while (!stub.isClosed()) {
            try (Socket upstream = stub.accept()) {
                upstream.getInputStream().read(new byte[4096]);
                upstream.getOutputStream().write("HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\npart".getBytes(StandardCharsets.US_ASCII));
                upstream.getOutputStream().flush();
                Thread.sleep(300);
            } catch (IOException | InterruptedException e) {
                return;
            }
        }
    }
}
