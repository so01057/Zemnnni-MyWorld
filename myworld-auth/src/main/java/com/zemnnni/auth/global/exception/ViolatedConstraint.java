package com.zemnnni.auth.global.exception;

import org.hibernate.exception.ConstraintViolationException;
import org.springframework.dao.DataIntegrityViolationException;

/**
 * @작성자 : zemnnni
 * @파일명 : ViolatedConstraint
 * @작성일 : 2026-12-26
 * @설명 : 저장할 때 걸린 DB 제약의 이름을 읽는다. 예외 문구에는 넣으려던 값이 들어 있어, 문구 대신 이 이름으로 가른다.
 */
public final class ViolatedConstraint {

    private ViolatedConstraint() {
    }

    /* 걸린 제약의 이름. 제약 위반이 아니거나 이름을 알 수 없으면 null */
    public static String nameOf(final DataIntegrityViolationException e) {
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            if (cause instanceof ConstraintViolationException violation && violation.getConstraintName() != null) {
                return violation.getConstraintName();
            }
        }
        return null;
    }
}
