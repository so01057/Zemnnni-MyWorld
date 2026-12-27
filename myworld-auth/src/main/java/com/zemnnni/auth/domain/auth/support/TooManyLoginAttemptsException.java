/**
 * @작성자 : zemnnni
 * @파일명 : TooManyLoginAttemptsException
 * @작성일 : 2026-12-27
 * @설명 : 한 아이디로 로그인을 잇달아 틀려 잠시 받지 않을 때 던진다(429 AUTH050, Retry-After).
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.springframework.http.HttpHeaders;

public class TooManyLoginAttemptsException extends ZemnnniException {

    private final long retryAfterSeconds;

    public TooManyLoginAttemptsException(final long retryAfterSeconds) {
        super(AuthErrorCode.TOO_MANY_LOGIN_ATTEMPTS);
        this.retryAfterSeconds = retryAfterSeconds;
    }

    @Override
    public HttpHeaders getHeaders() {
        final HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.RETRY_AFTER, String.valueOf(retryAfterSeconds));
        return headers;
    }
}
