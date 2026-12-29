package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.slf4j.LoggerFactory;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.cloud.gateway.filter.GlobalFilter;
import org.springframework.core.annotation.AnnotationAwareOrderComparator;
import org.springframework.http.HttpHeaders;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import reactor.core.Disposable;
import reactor.core.publisher.Mono;

import java.util.ArrayList;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ClientDisconnectFilterTest
 * @작성일 : 2026-12-30
 * @설명 : 취소로 끝난 요청 가운데 보낼 본문이 있던 것만 "사용자가 끊은 요청" 줄을 남기는지, 취소가 UpstreamCancelFilter보다
 *        ClientDisconnectFilter에 먼저 닿는지 검증
 */
class ClientDisconnectFilterTest {

    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();

    @BeforeEach
    void attachLogs() {
        logs.start();
        handlerLogger().addAppender(logs);
    }

    @AfterEach
    void detachLogs() {
        handlerLogger().detachAppender(logs);
    }

    @ParameterizedTest(name = "{0}: {1} -> {2}줄")
    @CsvSource({"-, -, 0", "Content-Length, 0, 0", "Content-Length, 5, 1", "Transfer-Encoding, chunked, 1"})
    @DisplayName("보낼 본문이 있는 요청이 취소됐을 때만 한 줄을 남긴다")
    void logsOnlyRequestsWithBody(final String header, final String value, final int lines) {
        MockServerHttpRequest.BodyBuilder request = MockServerHttpRequest.post("/api/v1/notify/upload");
        if (!"-".equals(header)) {
            request.header(header, value);
        }

        new ClientDisconnectFilter().filter(MockServerWebExchange.from(request.build()), exchange -> Mono.never())
                .subscribe().dispose();

        assertThat(logs.list).hasSize(lines);
    }

    @Test
    @DisplayName("뒤 서비스 연결의 이벤트 루프가 바빠도 취소한 스레드에서 바로 한 줄이 남는다")
    void seesCancelBeforeUpstreamCancelFilter() {
        List<GlobalFilter> filters = new ArrayList<>(List.of(new UpstreamCancelFilter(), new ClientDisconnectFilter()));
        AnnotationAwareOrderComparator.sort(filters);
        MockServerWebExchange exchange = MockServerWebExchange.from(
                MockServerHttpRequest.post("/api/v1/notify/upload").header(HttpHeaders.CONTENT_LENGTH, "5").build());

        try (EventLoopChannel upstream = new EventLoopChannel()) {
            GatewayFilterChain service = request -> Mono.deferContextual(context -> {
                context.<UpstreamRequestHandle>get(UpstreamRequestHandle.class.getName()).attach(upstream.boundOperations());
                return Mono.never();
            });
            GatewayFilterChain inner = request -> filters.get(1).filter(request, service);
            Disposable request = filters.get(0).filter(exchange, inner).subscribe();
            upstream.hold();

            request.dispose();

            assertThat(logs.list).hasSize(1);
        }
    }

    private static Logger handlerLogger() {
        return (Logger) LoggerFactory.getLogger(GatewayErrorHandler.class);
    }
}
