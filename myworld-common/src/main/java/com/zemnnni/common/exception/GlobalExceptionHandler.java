package com.zemnnni.common.exception;

import com.zemnnni.common.trace.TraceId;
import lombok.extern.slf4j.Slf4j;
import org.springframework.context.MessageSource;
import org.springframework.context.i18n.LocaleContextHolder;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.HttpStatusCode;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.core.AuthenticationException;
import org.springframework.validation.FieldError;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.context.request.ServletWebRequest;
import org.springframework.web.context.request.WebRequest;
import org.springframework.web.servlet.mvc.method.annotation.ResponseEntityExceptionHandler;

import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : GlobalExceptionHandler
 * @작성일 : 2026-10-24
 * @설명 : 서블릿 서비스 공통 예외 핸들러. 모든 에러를 RFC 9457 ProblemDetail(application/problem+json)로 내린다.
 *
 *        - ZemnnniException·ResponseStatusException·Spring MVC 내부 예외는 부모(ResponseEntityExceptionHandler)가 변환하고,
 *          여기서 code(우리 코드가 없으면 상태별 COMMON 코드)와 traceId를 붙인다.
 *        - 검증 실패는 COMMON400 + errors[{field, message}].
 *        - @PreAuthorize 거부(인증 없음 401 / 권한 없음 403)는 500으로 삼키지 않도록 직접 변환한다.
 *        - 처리되지 않은 예외는 500 COMMON500 + 고정 문구. 원인은 로그에만 남긴다.
 *        - 에러 로깅은 여기서 한 번만 한다: 5xx ERROR(스택 포함), 401·404 INFO, 그 밖의 4xx WARN(스택 없음).
 *        - 로그의 path는 redactPath를 거친다: 쿼리 문자열과 경로 매개변수(; 뒤)는 버리고, 토큰처럼 보이는 경로 조각은
 *          {redacted}로 바꾼다. 응답 본문의 instance는 요청한 쪽이 이미 아는 값이라 그대로 둔다.
 *
 *        공통 자동 설정(ExceptionHandlingAutoConfiguration)이 등록한다. 서비스별 처리가 필요하면 상속해 빈으로 등록하면
 *        자동 설정은 물러난다.
 */
@Slf4j
@RestControllerAdvice
public class GlobalExceptionHandler extends ResponseEntityExceptionHandler {

    static final String REDACTED = "{redacted}";

    /* 토큰처럼 보이는 값: 영문·숫자·-·_(퍼센트 인코딩 포함)만 20자 이상 이어진 것 */
    private static final Pattern TOKEN_LIKE = Pattern.compile("(?:[A-Za-z0-9_-]|%[0-9A-Fa-f]{2}){20,}+");

    /* 검증 실패: 필드별 메시지를 errors[]로 */
    @Override
    protected ResponseEntity<Object> handleMethodArgumentNotValid(final MethodArgumentNotValidException ex,
                                                                  final HttpHeaders headers,
                                                                  final HttpStatusCode status,
                                                                  final WebRequest request) {
        ProblemDetail problem = problemFor(CommonErrorCode.INVALID_REQUEST);
        List<Map<String, String>> errors = ex.getBindingResult().getFieldErrors().stream()
                .map(GlobalExceptionHandler::toFieldError)
                .toList();
        problem.setProperty("errors", errors);
        return handleExceptionInternal(ex, problem, headers, HttpStatus.BAD_REQUEST, request);
    }

    /* @PreAuthorize: 인증 정보 없음 */
    @ExceptionHandler(AuthenticationException.class)
    public ResponseEntity<Object> handleAuthentication(final AuthenticationException ex, final WebRequest request) {
        return handleExceptionInternal(ex, problemFor(CommonErrorCode.UNAUTHORIZED), new HttpHeaders(), HttpStatus.UNAUTHORIZED, request);
    }

    /* @PreAuthorize: 권한 없음 */
    @ExceptionHandler(AccessDeniedException.class)
    public ResponseEntity<Object> handleAccessDenied(final AccessDeniedException ex, final WebRequest request) {
        return handleExceptionInternal(ex, problemFor(CommonErrorCode.FORBIDDEN), new HttpHeaders(), HttpStatus.FORBIDDEN, request);
    }

    /* 처리되지 않은 예외: 고정 문구, 원인은 로그에만 */
    @ExceptionHandler(Exception.class)
    public ResponseEntity<Object> handleUnexpected(final Exception ex, final WebRequest request) {
        return handleExceptionInternal(ex, problemFor(CommonErrorCode.INTERNAL_ERROR), new HttpHeaders(), HttpStatus.INTERNAL_SERVER_ERROR, request);
    }

    /* 모든 에러 응답의 공통 마무리: code·traceId 확장 속성, 로깅 */
    @Override
    protected ResponseEntity<Object> handleExceptionInternal(final Exception ex, final Object body, final HttpHeaders headers,
                                                             final HttpStatusCode statusCode, final WebRequest request) {
        ResponseEntity<Object> response = super.handleExceptionInternal(ex, body, headers, statusCode, request);
        if (response == null) {
            return null;
        }
        String traceId = TraceId.current();
        if (response.getBody() instanceof ProblemDetail problem) {
            Map<String, Object> properties = problem.getProperties();
            if (properties == null || !properties.containsKey("code")) {
                problem.setProperty("code", CommonErrorCode.forStatus(statusCode).getCode());
            }
            problem.setProperty("traceId", traceId);
            if (problem.getInstance() == null && request instanceof ServletWebRequest servletRequest) {
                problem.setInstance(URI.create(servletRequest.getRequest().getRequestURI()));
            }
            logError(ex, problem, statusCode, traceId, request);
        }
        return response;
    }

    private ProblemDetail problemFor(final ErrorCode errorCode) {
        ProblemDetail problem = ProblemDetail.forStatus(errorCode.getStatus());
        problem.setDetail(resolve(errorCode));
        problem.setProperty("code", errorCode.getCode());
        return problem;
    }

    private String resolve(final ErrorCode errorCode) {
        MessageSource messageSource = getMessageSource();
        if (messageSource == null) {
            return null;
        }
        return messageSource.getMessage(errorCode.getMessageKey(), null, null, LocaleContextHolder.getLocale());
    }

    private static Map<String, String> toFieldError(final FieldError error) {
        Map<String, String> field = new LinkedHashMap<>();
        field.put("field", error.getField());
        field.put("message", error.getDefaultMessage() != null ? error.getDefaultMessage() : "");
        return field;
    }

    private void logError(final Exception ex, final ProblemDetail problem, final HttpStatusCode status,
                          final String traceId, final WebRequest request) {
        String path = (request instanceof ServletWebRequest servletRequest) ? redactPath(servletRequest.getRequest().getRequestURI()) : "";
        Object code = problem.getProperties() != null ? problem.getProperties().get("code") : null;
        if (status.is5xxServerError()) {
            log.error("[GlobalExceptionHandler] 서버 오류 code={} status={} path={} traceId={}", code, status.value(), path, traceId, ex);
        } else if (status.value() == HttpStatus.UNAUTHORIZED.value() || status.value() == HttpStatus.NOT_FOUND.value()) {
            log.info("[GlobalExceptionHandler] 요청 거절 code={} status={} path={} traceId={} detail={}", code, status.value(), path, traceId, problem.getDetail());
        } else {
            log.warn("[GlobalExceptionHandler] 요청 거절 code={} status={} path={} traceId={} detail={}", code, status.value(), path, traceId, problem.getDetail());
        }
    }

    /* 로그에 남길 주소: 쿼리 문자열과 경로 매개변수는 버리고, 토큰처럼 보이는 값이 든 경로 조각은 통째로 가린다 */
    static String redactPath(final String uri) {
        if (uri == null || uri.isEmpty()) {
            return "";
        }
        String path = uri;
        int end = indexOfAny(path, '?', '#');
        if (end >= 0) {
            path = path.substring(0, end);
        }
        String[] segments = path.split("/", -1);
        StringBuilder redacted = new StringBuilder(path.length());
        for (int i = 0; i < segments.length; i++) {
            if (i > 0) {
                redacted.append('/');
            }
            String segment = segments[i];
            int parameters = segment.indexOf(';');
            if (parameters >= 0) {
                segment = segment.substring(0, parameters);
            }
            redacted.append(TOKEN_LIKE.matcher(segment).find() ? REDACTED : segment);
        }
        return redacted.toString();
    }

    private static int indexOfAny(final String value, final char first, final char second) {
        for (int i = 0; i < value.length(); i++) {
            char current = value.charAt(i);
            if (current == first || current == second) {
                return i;
            }
        }
        return -1;
    }
}
