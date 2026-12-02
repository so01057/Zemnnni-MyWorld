package com.zemnnni.common.exception;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.http.ProblemDetail;
import org.springframework.http.converter.json.ProblemDetailJacksonMixin;

import java.net.URI;

/**
 * @작성자 : zemnnni
 * @파일명 : ProblemDetails
 * @작성일 : 2026-10-28
 * @설명 : 컨트롤러 밖(서블릿 필터·게이트웨이 WebFlux 필터)에서 에러 응답을 직접 쓸 때 쓰는 ProblemDetail 생성·직렬화.
 *        공통 예외 핸들러와 같은 모양(code·traceId·instance, 확장 속성은 최상위로 펼침)을 보장한다.
 *        웹 스택(서블릿/리액티브)에 묶이지 않도록 응답 쓰기는 호출하는 쪽이 한다.
 */
public final class ProblemDetails {

    /* ProblemDetailJacksonMixin: properties(code·traceId 등)를 "properties" 아래가 아니라 최상위 필드로 직렬화 */
    private static final ObjectMapper MAPPER = new ObjectMapper().addMixIn(ProblemDetail.class, ProblemDetailJacksonMixin.class);

    private ProblemDetails() {
    }

    /* detail은 호출하는 쪽이 MessageSource로 해석해 넘긴다(없으면 null) */
    public static ProblemDetail of(final ErrorCode errorCode, final String detail, final String instancePath, final String traceId) {
        ProblemDetail problem = ProblemDetail.forStatus(errorCode.getStatus());
        problem.setDetail(detail);
        if (instancePath != null) {
            problem.setInstance(URI.create(instancePath));
        }
        problem.setProperty("code", errorCode.getCode());
        problem.setProperty("traceId", traceId);
        return problem;
    }

    public static byte[] toJsonBytes(final ProblemDetail problem) {
        try {
            return MAPPER.writeValueAsBytes(problem);
        } catch (JsonProcessingException e) {
            /* ProblemDetail은 단순 값만 담으므로 정상적으로는 일어나지 않는다 */
            throw new IllegalStateException("ProblemDetail 직렬화 실패", e);
        }
    }
}
