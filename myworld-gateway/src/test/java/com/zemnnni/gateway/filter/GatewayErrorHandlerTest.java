package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.slf4j.LoggerFactory;
import org.springframework.context.support.ResourceBundleMessageSource;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import org.springframework.web.server.ResponseStatusException;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayErrorHandlerTest
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이 자신의 오류 응답이 브라우저 요청에는 짧은 안내 화면, API 요청에는 ProblemDetail JSON이고,
 *        둘 다 Cache-Control: no-store와 X-Content-Type-Options: nosniff를 싣는지, 로그의 주소가 가려지는지 검증
 */
class GatewayErrorHandlerTest {

    private final String fakeToken = UUID.randomUUID().toString().replace("-", "");

    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();

    private GatewayErrorHandler handler;

    @BeforeEach
    void setUp() {
        ResourceBundleMessageSource messageSource = new ResourceBundleMessageSource();
        messageSource.setBasenames("common-messages");
        messageSource.setDefaultEncoding("UTF-8");
        handler = new GatewayErrorHandler(new GatewayProblemWriter(messageSource));
        logs.start();
        ((Logger) LoggerFactory.getLogger(GatewayErrorHandler.class)).addAppender(logs);
    }

    @AfterEach
    void detachLogs() {
        ((Logger) LoggerFactory.getLogger(GatewayErrorHandler.class)).detachAppender(logs);
    }

    @Test
    @DisplayName("브라우저 요청의 404에는 요청 값이 들어 있지 않은 짧은 안내 화면을 주고 no-store와 nosniff를 싣는다")
    void writesShortHtmlNotice_forBrowserRequest() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest
                .method(HttpMethod.GET, URI.create("/no-such/" + fakeToken + "?q=" + fakeToken))
                .header("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8").build());

        /* when */
        handler.handle(exchange, new ResponseStatusException(HttpStatus.NOT_FOUND)).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(exchange.getResponse().getHeaders().getContentType()).isEqualTo(new MediaType(MediaType.TEXT_HTML, StandardCharsets.UTF_8));
        assertThat(exchange.getResponse().getHeaders().getCacheControl()).isEqualTo("no-store");
        assertThat(exchange.getResponse().getHeaders().getFirst("X-Content-Type-Options")).isEqualTo("nosniff");
        String body = exchange.getResponse().getBodyAsString().block();
        assertThat(body).contains("요청을 처리할 수 없어요").doesNotContain("Whitelabel").doesNotContain(fakeToken).doesNotContain("no-such");
        assertThat(logs.list).extracting(ILoggingEvent::getFormattedMessage)
                .anyMatch(line -> line.contains("status=404 path=/no-such/{redacted} "))
                .noneMatch(line -> line.contains(fakeToken));
    }

    @Test
    @DisplayName("API 요청의 404에는 ProblemDetail JSON(COMMON404)을 주고 no-store와 nosniff를 싣는다")
    void writesProblemJson_forApiRequest() {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/no-such/path")
                .header("Accept", "application/json, */*").header("X-Trace-Id", "trace-gateway-2").build());

        /* when */
        handler.handle(exchange, new ResponseStatusException(HttpStatus.NOT_FOUND)).block();

        /* then */
        assertThat(exchange.getResponse().getStatusCode()).isEqualTo(HttpStatus.NOT_FOUND);
        assertThat(exchange.getResponse().getHeaders().getContentType()).isEqualTo(MediaType.APPLICATION_PROBLEM_JSON);
        assertThat(exchange.getResponse().getHeaders().getCacheControl()).isEqualTo("no-store");
        assertThat(exchange.getResponse().getHeaders().getFirst("X-Content-Type-Options")).isEqualTo("nosniff");
        String body = exchange.getResponse().getBodyAsString().block();
        assertThat(body).contains("\"code\":\"COMMON404\"").contains("\"status\":404").contains("\"traceId\":\"trace-gateway-2\"");
    }

    @ParameterizedTest
    @ValueSource(strings = {"text/*", "text/html;q=0", "text/html;q=0, application/json", "text/plain", "*/*"})
    @DisplayName("Accept에 text/html이 q=0이 아닌 값으로 있지 않으면 ProblemDetail JSON을 준다")
    void writesProblemJson_whenHtmlIsNotAccepted(final String accept) {
        /* given */
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/no-such/path")
                .header("Accept", accept).build());

        /* when */
        handler.handle(exchange, new ResponseStatusException(HttpStatus.NOT_FOUND)).block();

        /* then */
        assertThat(exchange.getResponse().getHeaders().getContentType()).as(accept).isEqualTo(MediaType.APPLICATION_PROBLEM_JSON);
    }

    @Test
    @DisplayName("5xx 로그에는 예외 종류와 스택 프레임만 남기고 예외 객체, 예외 문구, 덧붙은 정보는 남기지 않는다")
    void logsOnlyExceptionTypesAndFrames_forServerErrors() {
        /* given */
        IllegalStateException failure = new IllegalStateException("detail-" + fakeToken, new java.net.ConnectException("cause-" + fakeToken));
        failure.addSuppressed(new RuntimeException("note-" + fakeToken));
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest
                .method(HttpMethod.GET, URI.create("/api/v1/plan/" + fakeToken + "?q=" + fakeToken)).build());

        /* when */
        handler.handle(exchange, failure).block();

        /* then */
        assertThat(logs.list).hasSize(1);
        ILoggingEvent event = logs.list.get(0);
        assertThat(event.getThrowableProxy()).isNull();
        assertThat(event.getFormattedMessage())
                .contains("status=500 path=/api/v1/plan/{redacted} reason=IllegalStateException")
                .contains("java.lang.IllegalStateException")
                .contains("Caused by: java.net.ConnectException")
                .contains("\tat " + GatewayErrorHandlerTest.class.getName())
                .doesNotContain(fakeToken)
                .doesNotContain("RuntimeException");
    }

    @Test
    @DisplayName("처리하지 못한 예외는 500 ProblemDetail(COMMON500)이고 예외 문구를 응답에 싣지 않으며, 상태별 코드가 없는 504는 상태를 그대로 둔다")
    void writesProblemJson_forServerErrors() {
        /* given */
        MockServerWebExchange unexpected = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/plan/events").build());
        MockServerWebExchange timeout = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/plan/events").build());

        /* when */
        handler.handle(unexpected, new IllegalStateException("downstream-detail")).block();
        handler.handle(timeout, new ResponseStatusException(HttpStatus.GATEWAY_TIMEOUT)).block();

        /* then */
        assertThat(unexpected.getResponse().getStatusCode()).isEqualTo(HttpStatus.INTERNAL_SERVER_ERROR);
        assertThat(unexpected.getResponse().getBodyAsString().block())
                .contains("\"code\":\"COMMON500\"").contains("\"status\":500").doesNotContain("downstream-detail");
        assertThat(timeout.getResponse().getStatusCode()).isEqualTo(HttpStatus.GATEWAY_TIMEOUT);
        assertThat(timeout.getResponse().getBodyAsString().block()).contains("\"code\":\"COMMON500\"").contains("\"status\":504");
    }
}
