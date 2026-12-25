package com.zemnnni.gateway.filter;

import com.zemnnni.common.exception.ErrorCode;
import com.zemnnni.common.exception.ProblemDetails;
import com.zemnnni.common.trace.TraceId;
import org.springframework.context.MessageSource;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.MediaType;
import org.springframework.http.ProblemDetail;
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
        return write(exchange, errorCode, errorCode.getStatus());
    }

    /* 상태별 코드가 따로 없는 상태(502·504 등)는 가까운 공통 코드의 문구를 쓰되 상태는 그대로 내린다 */
    public Mono<Void> write(final ServerWebExchange exchange, final ErrorCode errorCode, final HttpStatusCode status) {
        String detail = messageSource.getMessage(errorCode.getMessageKey(), null, null, resolveLocale(exchange));
        String traceId = exchange.getRequest().getHeaders().getFirst(TraceId.HEADER);
        /* instance는 디코드하지 않은 경로로 쓴다(디코드한 값은 주소로 쓸 수 없는 글자를 담을 수 있다) */
        ProblemDetail problem = ProblemDetails.of(errorCode, detail, exchange.getRequest().getURI().getRawPath(),
                traceId != null ? traceId : TraceId.generate());
        problem.setStatus(status.value());
        byte[] body = ProblemDetails.toJsonBytes(problem);

        ServerHttpResponse response = exchange.getResponse();
        response.setStatusCode(status);
        response.getHeaders().setContentType(MediaType.APPLICATION_PROBLEM_JSON);
        setErrorHeaders(response.getHeaders());
        DataBuffer buffer = response.bufferFactory().wrap(body);
        return response.writeWith(Mono.just(buffer));
    }

    /* 게이트웨이가 직접 쓰는 오류 응답은 저장하지 않게 하고, 본문을 Content-Type과 다르게 읽지 않게 한다 */
    static void setErrorHeaders(final HttpHeaders headers) {
        headers.setCacheControl("no-store");
        headers.set("X-Content-Type-Options", "nosniff");
    }

    private Locale resolveLocale(final ServerWebExchange exchange) {
        String acceptLanguage = exchange.getRequest().getHeaders().getFirst(HttpHeaders.ACCEPT_LANGUAGE);
        if (acceptLanguage == null || acceptLanguage.isBlank()) {
            return Locale.KOREAN;
        }
        return exchange.getRequest().getHeaders().getAcceptLanguageAsLocales().stream().findFirst().orElse(Locale.KOREAN);
    }
}
