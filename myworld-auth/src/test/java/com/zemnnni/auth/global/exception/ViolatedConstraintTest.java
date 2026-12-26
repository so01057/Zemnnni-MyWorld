package com.zemnnni.auth.global.exception;

import org.hibernate.exception.ConstraintViolationException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.postgresql.util.PSQLException;
import org.postgresql.util.ServerErrorMessage;
import org.springframework.dao.DataIntegrityViolationException;

import java.sql.SQLException;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ViolatedConstraintTest
 * @작성일 : 2026-12-26
 * @설명 : 걸린 제약의 이름을 드라이버가 따로 주는 값에서 읽는지 본다. 문구는 영어가 아닌 지어낸 값이다.
 */
class ViolatedConstraintTest {

    /* 서버 오류 응답의 꼴: 필드마다 종류 글자 하나, 값, NUL. M은 문구, n은 제약 이름 */
    private static PSQLException driverError(final String constraint) {
        String fields = "SERROR\0C23505\0M지어낸 중복 오류 문구\0" + (constraint == null ? "" : "n" + constraint + "\0");
        return new PSQLException(new ServerErrorMessage(fields));
    }

    private static DataIntegrityViolationException violation(final SQLException cause, final String hibernateName) {
        return new DataIntegrityViolationException("made-up",
                new ConstraintViolationException("made-up", cause, hibernateName));
    }

    @Test
    @DisplayName("Hibernate가 문구에서 이름을 읽지 못해도 드라이버가 준 제약 이름을 읽는다")
    void readsDriverValue() {
        assertThat(ViolatedConstraint.nameOf(violation(driverError("uq_made_up"), null))).isEqualTo("uq_made_up");
    }

    @Test
    @DisplayName("드라이버가 준 이름이 Hibernate가 준 이름보다 먼저다")
    void driverValueWins() {
        assertThat(ViolatedConstraint.nameOf(violation(driverError("uq_made_up"), "other_name"))).isEqualTo("uq_made_up");
    }

    @Test
    @DisplayName("드라이버에 이름이 없으면 Hibernate가 준 이름을 쓴다")
    void fallsBackToHibernateName() {
        assertThat(ViolatedConstraint.nameOf(violation(driverError(null), "uq_made_up"))).isEqualTo("uq_made_up");
    }

    @Test
    @DisplayName("어느 쪽에도 이름이 없으면 null이다")
    void nullWithoutName() {
        assertThat(ViolatedConstraint.nameOf(violation(driverError(null), null))).isNull();
        assertThat(ViolatedConstraint.nameOf(new DataIntegrityViolationException("made-up"))).isNull();
    }
}
