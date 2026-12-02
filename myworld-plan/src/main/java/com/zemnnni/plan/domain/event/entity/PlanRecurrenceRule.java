/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanRecurrenceRule
 * @작성일 : 2026-07-27
 * @설명 : 반복 일정의 패턴 자체를 저장하는 규칙 엔티티. 회차는 등록 시점에 미리 만들지 않고
 *         조회 구간(from~to)에 맞춰 그때그때 전개(RecurrenceExpansionService)한다.
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Entity
@Table(name = "pl_recurrence_rules")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanRecurrenceRule extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "calendar_id", nullable = false, length = 26)
    private String calendarId;

    @Column(nullable = false, length = 200)
    private String title;

    @Column(length = 2000)
    private String memo;

    @Column(name = "anchor_start_dt", nullable = false)
    private LocalDateTime anchorStartDt; /* 첫 회차 시작 일시 - 회차별 시각(time-of-day) 산출 기준 */

    @Column(name = "duration_minutes", nullable = false)
    private Integer durationMinutes; /* 모든 회차에 동일하게 적용되는 소요 시간(분) */

    @Column(name = "all_day_yn", length = 1, nullable = false)
    private String allDayYn;

    @Column(length = 20)
    private String color;

    @Column(name = "recurrence_type", nullable = false, length = 10)
    private String recurrenceType; /* WEEKLY | MONTHLY | YEARLY */

    @Column(length = 20)
    private String weekdays; /* WEEKLY 전용 - "0,2,4" 형태 CSV (0=일~6=토) */

    @Column(name = "monthly_mode", length = 20)
    private String monthlyMode; /* MONTHLY 전용 - DAY_OF_MONTH | NTH_WEEKDAY */

    @Column(name = "week_of_month")
    private Integer weekOfMonth; /* MONTHLY+NTH_WEEKDAY 전용 - 1~4 또는 -1(마지막주) */

    @Column(name = "day_of_week")
    private Integer dayOfWeek; /* MONTHLY+NTH_WEEKDAY 전용 - 0(일)~6(토) */

    @Column(name = "anchor_date", nullable = false)
    private LocalDate anchorDate; /* 첫 회차 날짜 - 패턴 계산의 기준점 */

    @Column(name = "until_date")
    private LocalDate untilDate; /* 반복 종료일(포함), null이면 끝없이 반복 */

    @Column(name = "avoid_weekend_yn", length = 1)
    private String avoidWeekendYn;

    @Column(name = "avoid_holiday_yn", length = 1)
    private String avoidHolidayYn;

    @Column(name = "adjust_direction", length = 10)
    private String adjustDirection; /* BEFORE | AFTER */
}
