package com.zemnnni.plan.global.util;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.LocalDate;

import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : QueryRangesTest
 * @작성일 : 2026-12-02
 * @설명 : 기간 조회 목록의 최대 기간(400일)과 역순 기간 거절 검증 (B-9)
 */
class QueryRangesTest {

    private static final LocalDate FROM = LocalDate.of(2026, 1, 1);

    @Test
    @DisplayName("시작일과 종료일을 포함해 400일까지는 허용한다")
    void allowsUpToMaxDays() {
        assertThatCode(() -> QueryRanges.check(FROM, FROM.plusDays(QueryRanges.MAX_DAYS - 1))).doesNotThrowAnyException();
        assertThatCode(() -> QueryRanges.check(FROM, FROM)).doesNotThrowAnyException();
    }

    @Test
    @DisplayName("400일을 넘으면 PLAN044로 거절한다")
    void rejectsLongerThanMaxDays() {
        assertThatThrownBy(() -> QueryRanges.check(FROM, FROM.plusDays(QueryRanges.MAX_DAYS)))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode())
                .isEqualTo(PlanErrorCode.QUERY_RANGE_TOO_LONG);
    }

    @Test
    @DisplayName("종료일이 시작일보다 앞서거나 비어 있으면 PLAN043으로 거절한다")
    void rejectsReversedOrMissing() {
        assertThatThrownBy(() -> QueryRanges.check(FROM, FROM.minusDays(1)))
                .extracting(e -> ((ZemnnniException) e).getErrorCode())
                .isEqualTo(PlanErrorCode.QUERY_RANGE_INVALID);
        assertThatThrownBy(() -> QueryRanges.check(null, FROM))
                .extracting(e -> ((ZemnnniException) e).getErrorCode())
                .isEqualTo(PlanErrorCode.QUERY_RANGE_INVALID);
    }
}
