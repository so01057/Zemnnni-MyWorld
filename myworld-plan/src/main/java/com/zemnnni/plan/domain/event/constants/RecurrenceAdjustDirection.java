package com.zemnnni.plan.domain.event.constants;

/* 반복 일정이 주말/공휴일과 겹칠 때 이동할 방향 - 월급 지급일처럼 영업일 기준 처리가 필요한 경우 사용 */
public enum RecurrenceAdjustDirection {
    BEFORE,
    AFTER
}
