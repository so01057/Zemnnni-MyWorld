/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyLimitException
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 만들기의 횟수 제한에 걸렸을 때 던진다(429, Retry-After).
 *         너무 자주 만들면 AUTH056, 비밀번호를 잇달아 틀리면 AUTH060
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.springframework.http.HttpHeaders;

public class ApiKeyLimitException extends ZemnnniException {

    private final long retryAfterSeconds;

    public ApiKeyLimitException(final AuthErrorCode errorCode, final long retryAfterSeconds) {
        super(errorCode);
        this.retryAfterSeconds = retryAfterSeconds;
    }

    @Override
    public HttpHeaders getHeaders() {
        final HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.RETRY_AFTER, String.valueOf(retryAfterSeconds));
        return headers;
    }
}
