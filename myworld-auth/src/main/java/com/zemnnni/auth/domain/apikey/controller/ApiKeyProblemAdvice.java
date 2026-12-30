/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyProblemAdvice
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 API의 오류 답에서 주소 칸(instance)을 목록 주소로 맞춘다(T-159e).
 *         공통 핸들러는 받은 주소를 그대로 적으므로, 주소 끝에 온 값이 답에 되돌아간다.
 */
package com.zemnnni.auth.domain.apikey.controller;

import org.springframework.core.MethodParameter;
import org.springframework.http.MediaType;
import org.springframework.http.ProblemDetail;
import org.springframework.http.converter.HttpMessageConverter;
import org.springframework.http.server.ServerHttpRequest;
import org.springframework.http.server.ServerHttpResponse;
import org.springframework.http.server.ServletServerHttpRequest;
import org.springframework.web.bind.annotation.ControllerAdvice;
import org.springframework.web.servlet.HandlerMapping;
import org.springframework.web.servlet.mvc.method.annotation.ResponseBodyAdvice;

import java.net.URI;

@ControllerAdvice
public class ApiKeyProblemAdvice implements ResponseBodyAdvice<Object> {

    @Override
    public boolean supports(final MethodParameter returnType, final Class<? extends HttpMessageConverter<?>> converterType) {
        return true;
    }

    @Override
    public Object beforeBodyWrite(final Object body, final MethodParameter returnType, final MediaType contentType,
                                  final Class<? extends HttpMessageConverter<?>> converterType,
                                  final ServerHttpRequest request, final ServerHttpResponse response) {
        if (body instanceof ProblemDetail problem && request instanceof ServletServerHttpRequest servletRequest
                && isApiKeyPath(servletRequest.getServletRequest().getAttribute(HandlerMapping.BEST_MATCHING_PATTERN_ATTRIBUTE))) {
            problem.setInstance(URI.create(ApiKeyController.PATH));
        }
        return body;
    }

    /* 받은 주소가 아니라 맞은 경로의 모양으로 본다. 주소를 다르게 적어도 같다 */
    private static boolean isApiKeyPath(final Object pattern) {
        return pattern != null && pattern.toString().startsWith(ApiKeyController.PATH);
    }
}
