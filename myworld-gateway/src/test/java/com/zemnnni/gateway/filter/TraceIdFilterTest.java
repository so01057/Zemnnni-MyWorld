package com.zemnnni.gateway.filter;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.cloud.gateway.filter.GatewayFilterChain;
import org.springframework.mock.http.server.reactive.MockServerHttpRequest;
import org.springframework.mock.web.server.MockServerWebExchange;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceIdFilterTest
 * @작성일 : 2026-10-24
 * @설명 : 게이트웨이가 X-Trace-Id를 만들거나 이어 써서 하위 서비스 요청과 응답 헤더에 넣는지 검증 (B-6)
 */
class TraceIdFilterTest {

    private final TraceIdFilter filter = new TraceIdFilter();

    private String forwardedTraceId(final MockServerWebExchange exchange) {
        AtomicReference<ServerWebExchange> forwarded = new AtomicReference<>();
        GatewayFilterChain chain = ex -> {
            forwarded.set(ex);
            return Mono.empty();
        };
        filter.filter(exchange, chain).block();
        return forwarded.get().getRequest().getHeaders().getFirst("X-Trace-Id");
    }

    @Test
    @DisplayName("X-Trace-Id가 없으면 새로 만들어 하위 요청과 응답 헤더에 같은 값을 넣는다")
    void generatesWhenMissing() {
        MockServerWebExchange exchange = MockServerWebExchange.from(MockServerHttpRequest.get("/api/v1/plan/events").build());

        String traceId = forwardedTraceId(exchange);

        assertThat(traceId).matches("[0-9a-f]{32}");
        assertThat(exchange.getResponse().getHeaders().getFirst("X-Trace-Id")).isEqualTo(traceId);
    }

    @Test
    @DisplayName("형식이 맞는 X-Trace-Id는 이어 쓰고, 이상한 값은 새로 만든다")
    void keepsValidAndReplacesInvalid() {
        MockServerWebExchange valid = MockServerWebExchange.from(MockServerHttpRequest.get("/")
                .header("X-Trace-Id", "client-trace-42").build());
        MockServerWebExchange invalid = MockServerWebExchange.from(MockServerHttpRequest.get("/")
                .header("X-Trace-Id", "bad value with spaces").build());

        assertThat(forwardedTraceId(valid)).isEqualTo("client-trace-42");
        assertThat(forwardedTraceId(invalid)).matches("[0-9a-f]{32}");
    }
}
