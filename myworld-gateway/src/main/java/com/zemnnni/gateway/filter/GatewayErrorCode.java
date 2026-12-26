package com.zemnnni.gateway.filter;

import com.zemnnni.common.exception.ErrorCode;
import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayErrorCode
 * @작성일 : 2026-12-26
 * @설명 : 게이트웨이만 내는 에러 코드. 문구는 gateway-messages.properties에 둔다.
 */
public enum GatewayErrorCode implements ErrorCode {

    TOO_MANY_REQUESTS(HttpStatus.TOO_MANY_REQUESTS, "GATEWAY429", "error.gateway.429");

    private final HttpStatus status;
    private final String code;
    private final String messageKey;

    GatewayErrorCode(final HttpStatus status, final String code, final String messageKey) {
        this.status = status;
        this.code = code;
        this.messageKey = messageKey;
    }

    @Override
    public HttpStatus getStatus() {
        return status;
    }

    @Override
    public String getCode() {
        return code;
    }

    @Override
    public String getMessageKey() {
        return messageKey;
    }
}
