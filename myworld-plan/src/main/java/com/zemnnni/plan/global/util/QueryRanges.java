package com.zemnnni.plan.global.util;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.plan.global.exception.PlanErrorCode;

import java.time.LocalDate;
import java.time.temporal.ChronoUnit;

/**
 * @작성자 : zemnnni
 * @파일명 : QueryRanges
 * @작성일 : 2026-12-02
 * @설명 : 기간(from~to)으로 조회하는 목록의 범위 검증 (B-9). 반복 일정 전개·예측 계산 비용이 기간에 비례하므로
 *        최대 기간을 둔다. 400일은 월·주 화면과 칸반, 연간 보기까지 담는 값이다.
 */
public final class QueryRanges {

    public static final int MAX_DAYS = 400;

    private QueryRanges() {
    }

    /* from·to 모두 포함하는 날짜 기준. to가 from보다 앞서거나 기간이 MAX_DAYS일을 넘으면 거절 */
    public static void check(final LocalDate from, final LocalDate to) {
        if (from == null || to == null || to.isBefore(from)) {
            throw new ZemnnniException(PlanErrorCode.QUERY_RANGE_INVALID);
        }
        if (ChronoUnit.DAYS.between(from, to) + 1 > MAX_DAYS) {
            throw new ZemnnniException(PlanErrorCode.QUERY_RANGE_TOO_LONG, MAX_DAYS);
        }
    }
}
