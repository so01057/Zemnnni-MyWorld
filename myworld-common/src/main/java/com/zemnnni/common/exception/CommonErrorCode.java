package com.zemnnni.common.exception;

import org.springframework.http.HttpStatus;
import org.springframework.http.HttpStatusCode;

/**
 * @작성자 : zemnnni
 * @파일명 : CommonErrorCode
 * @작성일 : 2026-10-24
 * @설명 : 서비스 공통 에러 코드. 문구는 common-messages.properties의 error.common.{코드번호}. COMMON4xx·5xx는 HTTP 상태별 기본 코드로, Spring 내부 예외(검증 실패, 지원하지 않는 메서드 등)에도 붙는다. COMMON1xx는 서비스마다 같은 형태로 있는 멤버십 기능(접근 정책·등급·정회원)과 접근 정책 필터 거절용.
 */
public enum CommonErrorCode implements ErrorCode {

    ACCESS_POLICY_NOT_FOUND(HttpStatus.NOT_FOUND, "COMMON101"),
    GRADE_NOT_FOUND(HttpStatus.NOT_FOUND, "COMMON102"),
    GRADE_CODE_DUPLICATED(HttpStatus.CONFLICT, "COMMON103"),
    SERVICE_MEMBER_NOT_FOUND(HttpStatus.NOT_FOUND, "COMMON104"),
    ALREADY_SERVICE_MEMBER(HttpStatus.CONFLICT, "COMMON105"),
    ADMIN_REQUIRED(HttpStatus.FORBIDDEN, "COMMON106"),
    ACCESS_GRADE_MISCONFIGURED(HttpStatus.FORBIDDEN, "COMMON107"),
    GRADE_REQUIRED(HttpStatus.FORBIDDEN, "COMMON108"),
    SERVICE_MEMBERSHIP_REQUIRED(HttpStatus.FORBIDDEN, "COMMON109"),
    GRADE_IN_USE(HttpStatus.CONFLICT, "COMMON110"),

    INVALID_REQUEST(HttpStatus.BAD_REQUEST, "COMMON400"),
    UNAUTHORIZED(HttpStatus.UNAUTHORIZED, "COMMON401"),
    FORBIDDEN(HttpStatus.FORBIDDEN, "COMMON403"),
    NOT_FOUND(HttpStatus.NOT_FOUND, "COMMON404"),
    METHOD_NOT_ALLOWED(HttpStatus.METHOD_NOT_ALLOWED, "COMMON405"),
    CONFLICT(HttpStatus.CONFLICT, "COMMON409"),
    UNSUPPORTED_MEDIA_TYPE(HttpStatus.UNSUPPORTED_MEDIA_TYPE, "COMMON415"),
    INTERNAL_ERROR(HttpStatus.INTERNAL_SERVER_ERROR, "COMMON500"),
    SERVICE_UNAVAILABLE(HttpStatus.SERVICE_UNAVAILABLE, "COMMON503");

    private final HttpStatus status;
    private final String code;

    CommonErrorCode(final HttpStatus status, final String code) {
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
        return "error.common." + code.substring("COMMON".length());
    }

    /* 우리 코드가 붙지 않은 예외(Spring 내부 예외 등)에 붙일 상태별 기본 코드. 해당 상태가 없으면 4xx는 COMMON400, 5xx는 COMMON500 */
    public static CommonErrorCode forStatus(final HttpStatusCode status) {
        for (CommonErrorCode value : values()) {
            if (value.code.equals("COMMON" + status.value())) {
                return value;
            }
        }
        return status.is5xxServerError() ? INTERNAL_ERROR : INVALID_REQUEST;
    }
}
