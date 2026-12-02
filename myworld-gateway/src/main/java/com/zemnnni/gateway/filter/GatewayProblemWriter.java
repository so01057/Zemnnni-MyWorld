package com.zemnnni.gateway.filter;

import com.zemnnni.common.exception.ErrorCode;
import com.zemnnni.common.exception.ProblemDetails;
import com.zemnnni.common.trace.TraceId;
import org.springframework.context.MessageSource;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.util.Locale;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayProblemWriter
 * @작성일 : 2026-10-24
 * @설명 : 게이트웨이 필터가 직접 거절할 때(401 등) 서비스의 공통 예외 핸들러와 같은 ProblemDetail 본문을 쓴다. 상태 코드만 설정하고 끝내지 않는다. 문구는 common-messages.properties(MessageSource)에서 해석하고, 본문 생성·직렬화는 common의 ProblemDetails를 쓴다.
 */
@Component
public class GatewayProblemWriter {

    private final MessageSource messageSource;

    public GatewayProblemWriter(final MessageSource messageSource) {
        this.messageSource = messageSource;
    }

    public Mono<Void> write(final ServerWebExchange exchange, final ErrorCode errorCode) {
        String detail = messageSource.getMessage(errorCode.getMessageKey(), null, null, resolveLocale(exchange));
        String traceId = exchange.getRequest().getHeaders().getFirst(TraceId.HEADER);
        byte[] body = ProblemDetails.toJsonBytes(ProblemDetails.of(errorCode, detail, exchange.getRequest().getURI().getPath(),
                traceId != null ? traceId : TraceId.generate()));

        ServerHttpResponse response = exchange.getResponse();
        response.setStatusCode(errorCode.getStatus());
        response.getHeaders().setContentType(MediaType.APPLICATION_PROBLEM_JSON);
        DataBuffer buffer = response.bufferFactory().wrap(body);
        return response.writeWith(Mono.just(buffer));
    }

    private Locale resolveLocale(final ServerWebExchange exchange) {
        String acceptLanguage = exchange.getRequest().getHeaders().getFirst(HttpHeaders.ACCEPT_LANGUAGE);
        if (acceptLanguage == null || acceptLanguage.isBlank()) {
            return Locale.KOREAN;
        }
        return exchange.getRequest().getHeaders().getAcceptLanguageAsLocales().stream().findFirst().orElse(Locale.KOREAN);
    }
}
