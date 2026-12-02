package com.zemnnni.invest.global.exception;

import com.zemnnni.common.exception.ErrorCode;
import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : InvestErrorCode
 * @작성일 : 2026-10-24
 * @설명 : invest(증권사 연동·주문·알림) 서비스 에러 코드. 문구는 messages.properties의 error.inv.{코드번호}. 한 번 배포한 코드의 의미는 바꾸지 않는다.
 */
public enum InvestErrorCode implements ErrorCode {

    BROKER_KEY_NOT_FOUND(HttpStatus.NOT_FOUND, "INV001"),
    BROKER_KEY_INACTIVE(HttpStatus.BAD_REQUEST, "INV002"),
    UNSUPPORTED_BROKER(HttpStatus.BAD_REQUEST, "INV003"),
    ORDER_TYPE_INVALID(HttpStatus.BAD_REQUEST, "INV004"),
    ORDER_QUANTITY_INVALID(HttpStatus.BAD_REQUEST, "INV005"),
    NOTIFICATION_SETTING_NOT_FOUND(HttpStatus.NOT_FOUND, "INV006"),
    WATCH_STOCK_NOT_FOUND(HttpStatus.NOT_FOUND, "INV007"),
    KAKAO_NOT_CONFIGURED(HttpStatus.SERVICE_UNAVAILABLE, "INV008"),
    NOTIFICATION_SEND_FAILED(HttpStatus.INTERNAL_SERVER_ERROR, "INV009"),
    NOTIFY_TIME_INVALID(HttpStatus.BAD_REQUEST, "INV010");

    private final HttpStatus status;
    private final String code;

    InvestErrorCode(final HttpStatus status, final String code) {
        this.status = status;
        this.code = code;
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
        return "error.inv." + code.substring("INV".length());
    }
}
