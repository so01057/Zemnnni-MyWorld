package com.zemnnni.common.exception;

import com.zemnnni.common.trace.TraceId;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.MessageSource;
import org.springframework.context.i18n.LocaleContextHolder;
import org.springframework.http.MediaType;

import java.io.IOException;
import java.nio.charset.StandardCharsets;

/**
 * @작성자 : zemnnni
 * @파일명 : ProblemDetailWriter
 * @작성일 : 2026-10-24
 * @설명 : 컨트롤러 밖(서블릿 필터)에서 거절할 때 공통 예외 핸들러와 같은 ProblemDetail 본문을 쓴다. 필터는 @RestControllerAdvice를 거치지 않으므로 code·traceId·instance를 여기서 붙인다.
 */
public final class ProblemDetailWriter {

    private ProblemDetailWriter() {
    }

    public static void write(final HttpServletRequest request, final HttpServletResponse response, final MessageSource messageSource,
                             final ErrorCode errorCode, final Object... args) throws IOException {
        String detail = messageSource != null
                ? messageSource.getMessage(errorCode.getMessageKey(), args, null, LocaleContextHolder.getLocale())
                : null;
        byte[] body = ProblemDetails.toJsonBytes(ProblemDetails.of(errorCode, detail, request.getRequestURI(), TraceId.current()));
        response.setStatus(errorCode.getStatus().value());
        response.setCharacterEncoding("UTF-8");
        response.setContentType(MediaType.APPLICATION_PROBLEM_JSON_VALUE);
        response.getWriter().write(new String(body, StandardCharsets.UTF_8));
    }
}
