package com.zemnnni.plan.domain.event.dto;

import lombok.*;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.List;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class RecurrenceRuleCreateRequest {

    private String calendarId;
    private String title;
    private String memo;
    private LocalDateTime startDt; /* 첫 회차 시작 - 요일/일자/월일 기준(anchor) 및 회차별 시각의 기준 */
    private LocalDateTime endDt;   /* 첫 회차 종료 - 회차 간 소요 시간(duration) 계산에 사용 */
    private String allDayYn;
    private String color;
    private List<String> assigneeUserIds;

    private String recurrenceType;      /* WEEKLY | MONTHLY | YEARLY */
    private LocalDate recurrenceUntil;  /* 반복 종료일(포함) - null이면 끝없이 반복 */

    private List<Integer> weekdays;     /* WEEKLY 전용 - 0(일)~6(토) 복수 선택. 비어있으면 시작일 요일 하나로 반복(하위호환) */

    private String monthlyMode;         /* MONTHLY 전용 - DAY_OF_MONTH | NTH_WEEKDAY, null/blank면 DAY_OF_MONTH */
    private Integer weekOfMonth;        /* MONTHLY+NTH_WEEKDAY 전용 - 1~4 또는 -1(마지막주) */
    private Integer dayOfWeek;          /* MONTHLY+NTH_WEEKDAY 전용 - 0(일)~6(토) */

    private String avoidWeekendYn;      /* 토/일과 겹치면 회피 */
    private String avoidHolidayYn;      /* 공휴일(pl_holidays.isHoliday=Y)과 겹치면 회피 */
    private String adjustDirection;     /* BEFORE | AFTER - 회피 옵션이 하나라도 Y면 필수 */
}
