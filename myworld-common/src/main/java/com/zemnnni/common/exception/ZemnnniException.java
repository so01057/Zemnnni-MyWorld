package com.zemnnni.common.exception;

import org.springframework.http.ProblemDetail;
import org.springframework.web.ErrorResponseException;

/**
 * @작성자 : zemnnni
 * @파일명 : ZemnnniException
 * @작성일 : 2026-10-24
 * @설명 : 사용자 응답으로 나가는 모든 비즈니스 예외. ErrorResponseException을 상속하므로 unchecked(트랜잭션 롤백)이고, 공통 예외 핸들러가 RFC 9457 ProblemDetail로 변환한다. detail 문구는 errorCode의 메시지 키를 MessageSource로 해석하며 args는 문구의 {0}, {1} 자리에 들어간다. 서비스 코드에서 문구를 직접 넣지 않는다.
 */
public class ZemnnniException extends ErrorResponseException {

    private final transient ErrorCode errorCode;

    public ZemnnniException(final ErrorCode errorCode, final Object... args) {
        this(errorCode, null, args);
    }

    /* 원인 예외를 보존해야 할 때(외부 연동 실패 등). 원인은 로그에만 남고 응답에는 나가지 않는다 */
    public ZemnnniException(final ErrorCode errorCode, final Throwable cause, final Object... args) {
        super(errorCode.getStatus(), ProblemDetail.forStatus(errorCode.getStatus()), cause, errorCode.getMessageKey(), args);
        this.errorCode = errorCode;
        getBody().setProperty("code", errorCode.getCode());
    }

    public ErrorCode getErrorCode() {
        return errorCode;
    }

    @Override
    public String getMessage() {
        return errorCode.getCode() + " " + errorCode.getMessageKey();
    }
}
