/**
 * @작성자 : zemnnni
 * @파일명 : UserRowLockTimeoutException
 * @작성일 : 2026-12-25
 * @설명 : 사용자 행 잠금을 기다리다 제한 시간을 넘겼을 때 던진다(503 AUTH048, Retry-After).
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.springframework.http.HttpHeaders;

public class UserRowLockTimeoutException extends ZemnnniException {

    public static final long RETRY_AFTER_SECONDS = 5;

    public UserRowLockTimeoutException(final Throwable cause) {
        super(AuthErrorCode.SESSION_BUSY, cause);
    }

    @Override
    public HttpHeaders getHeaders() {
        final HttpHeaders headers = new HttpHeaders();
        headers.set(HttpHeaders.RETRY_AFTER, String.valueOf(RETRY_AFTER_SECONDS));
        return headers;
    }
}
