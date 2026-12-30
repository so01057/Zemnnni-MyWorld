/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreateLimitException
 * @작성일 : 2026-12-30
 * @설명 : 한 사용자가 개인 API 키를 정해진 횟수보다 자주 만들 때 던진다(429 AUTH056, Retry-After).
 */
package com.zemnnni.auth.domain.apikey.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.springframework.http.HttpHeaders;

public class ApiKeyCreateLimitException extends ZemnnniException {

    private final long retryAfterSeconds;

    public ApiKeyCreateLimitException(final long retryAfterSeconds) {
        super(AuthErrorCode.API_KEY_CREATE_TOO_MANY);
        this.retryAfterSeconds = retryAfterSeconds;
    }

    @Override
    public HttpHeaders getHeaders() {
        final HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.RETRY_AFTER, String.valueOf(retryAfterSeconds));
        return headers;
    }
}
