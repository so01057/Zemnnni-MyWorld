package com.zemnnni.portfolio.global.exception;

import com.zemnnni.common.exception.ErrorCode;
import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : PortfolioErrorCode
 * @작성일 : 2026-10-24
 * @설명 : portfolio 서비스 에러 코드. 문구는 messages.properties의 error.pf.{코드번호}. 한 번 배포한 코드의 의미는 바꾸지 않는다.
 */
public enum PortfolioErrorCode implements ErrorCode {

    PORTFOLIO_NOT_FOUND(HttpStatus.NOT_FOUND, "PF001");

    private final HttpStatus status;
    private final String code;

    PortfolioErrorCode(final HttpStatus status, final String code) {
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
        return "error.pf." + code.substring("PF".length());
    }
}
