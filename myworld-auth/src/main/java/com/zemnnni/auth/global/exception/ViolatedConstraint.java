package com.zemnnni.auth.global.exception;

import org.hibernate.exception.ConstraintViolationException;
import org.postgresql.util.PSQLException;
import org.postgresql.util.ServerErrorMessage;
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

    /* 걸린 제약의 이름. 드라이버가 따로 주는 값을 먼저 쓰고, 없으면 Hibernate가 준 이름을 쓴다(Hibernate는 오류 문구에서 읽는다).
       제약 위반이 아니거나 이름을 알 수 없으면 null */
    public static String nameOf(final DataIntegrityViolationException e) {
        String hibernateName = null;
        for (Throwable cause = e; cause != null; cause = cause.getCause()) {
            if (cause instanceof PSQLException driverError) {
                ServerErrorMessage serverError = driverError.getServerErrorMessage();
                if (serverError != null && serverError.getConstraint() != null) {
                    return serverError.getConstraint();
                }
            } else if (hibernateName == null && cause instanceof ConstraintViolationException violation) {
                hibernateName = violation.getConstraintName();
            }
        }
        return hibernateName;
    }
}
