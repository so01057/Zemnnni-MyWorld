package com.zemnnni.gateway.filter;

import com.zemnnni.common.exception.CommonErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.web.reactive.error.ErrorWebExceptionHandler;
import org.springframework.core.annotation.Order;
import org.springframework.core.io.buffer.DataBuffer;
import org.springframework.http.HttpStatus;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.InvalidMediaTypeException;
import org.springframework.http.MediaType;
import org.springframework.http.server.reactive.ServerHttpRequest;
import org.springframework.http.server.reactive.ServerHttpResponse;
import org.springframework.stereotype.Component;
import org.springframework.web.server.ResponseStatusException;
import org.springframework.web.server.ServerWebExchange;
import reactor.core.publisher.Mono;

import java.nio.charset.StandardCharsets;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayErrorHandler
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이 자신이 내는 오류(라우트 없는 경로의 404, 서비스에 닿지 못한 5xx 등)의 응답을 쓴다. Spring Boot 기본 오류 처리기보다
 *        먼저 돌아(Order -2) 기본 오류 화면이 나가지 않는다. Accept가 HTML인 요청에는 짧은 안내 화면, 그 밖에는 필터 거절과 같은
 *        ProblemDetail JSON을 준다. 상태 코드는 그대로이고, 요청에서 온 값과 오류 내용은 응답에 싣지 않는다.
 *        로그의 주소는 GatewayLogPaths로 가린다.
 */
@Slf4j
@Component
@Order(-2)
public class GatewayErrorHandler implements ErrorWebExceptionHandler {

    private static final byte[] HTML = ("<!doctype html><html lang=\"ko\"><head><meta charset=\"utf-8\">"
            + "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">"
            + "<title>요청을 처리할 수 없어요</title></head><body>"
            + "<p>요청을 처리할 수 없어요.</p>"
            + "<p>주소를 다시 확인하거나 잠시 뒤에 다시 시도해 주세요.</p>"
            + "</body></html>").getBytes(StandardCharsets.UTF_8);

    private static final MediaType TEXT_HTML_UTF8 = new MediaType(MediaType.TEXT_HTML, StandardCharsets.UTF_8);

    private final GatewayProblemWriter problemWriter;

    public GatewayErrorHandler(final GatewayProblemWriter problemWriter) {
        this.problemWriter = problemWriter;
    }

    @Override
    public Mono<Void> handle(final ServerWebExchange exchange, final Throwable ex) {
        if (exchange.getResponse().isCommitted()) {
            return Mono.error(ex);
        }
        HttpStatusCode status = ex instanceof ResponseStatusException statusException
                ? statusException.getStatusCode() : HttpStatus.INTERNAL_SERVER_ERROR;
        logError(exchange.getRequest(), status, ex);

        if (acceptsHtml(exchange.getRequest())) {
            return writeHtml(exchange.getResponse(), status);
        }
        return problemWriter.write(exchange, CommonErrorCode.forStatus(status), status);
    }

    /* ResponseStatusException의 문구에는 요청 경로가 들어갈 수 있어 종류만 남긴다. 그 밖의 5xx는 원인을 찾을 수 있게 스택을 남긴다 */
    private void logError(final ServerHttpRequest request, final HttpStatusCode status, final Throwable ex) {
        String path = GatewayLogPaths.redact(request.getURI().getRawPath());
        String reason = ex.getClass().getSimpleName();
        if (!status.is5xxServerError()) {
            log.info("[GatewayErrorHandler] 요청 거절 status={} path={} reason={}", status.value(), path, reason);
        } else if (ex instanceof ResponseStatusException) {
            log.warn("[GatewayErrorHandler] 서버 오류 status={} path={} reason={}", status.value(), path, reason);
        } else {
            log.error("[GatewayErrorHandler] 서버 오류 status={} path={} reason={}", status.value(), path, reason, ex);
        }
    }

    private Mono<Void> writeHtml(final ServerHttpResponse response, final HttpStatusCode status) {
        response.setStatusCode(status);
        response.getHeaders().setContentType(TEXT_HTML_UTF8);
        GatewayProblemWriter.setErrorHeaders(response.getHeaders());
        DataBuffer buffer = response.bufferFactory().wrap(HTML);
        return response.writeWith(Mono.just(buffer));
    }

    /* 브라우저가 주소를 직접 연 요청: Accept에 text/html이 있다(모든 형식을 뜻하는 값만 있는 요청은 API로 본다) */
    private static boolean acceptsHtml(final ServerHttpRequest request) {
        try {
            return request.getHeaders().getAccept().stream()
                    .anyMatch(type -> !type.isWildcardType() && type.isCompatibleWith(MediaType.TEXT_HTML));
        } catch (InvalidMediaTypeException e) {
            return false;
        }
    }
}
