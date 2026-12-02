/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanEvent
 * @작성일 : 2026-07-03
 * @설명 : 공유 캘린더에 등록되는 일정(TODO) 엔티티
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Index;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Entity
@Table(name = "pl_events", indexes = {
        @Index(name = "uq_pl_events_rule_original_locdate", columnList = "recurrence_rule_id, original_locdate", unique = true)
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanEvent extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "calendar_id", nullable = false, length = 26)
    private String calendarId;

    @Column(nullable = false, length = 200)
    private String title;

    @Column(length = 2000)
    private String memo;

    @Column(name = "start_dt", nullable = false)
    private LocalDateTime startDt;

    @Column(name = "end_dt", nullable = false)
    private LocalDateTime endDt;

    @Column(name = "all_day_yn", length = 1, nullable = false)
    private String allDayYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */

    @Column(length = 20)
    private String color; /* null이면 프론트에서 소속 캘린더 색상으로 표시 */

    @Column(name = "recurrence_group_id", length = 26)
    private String recurrenceGroupId; /* [레거시] 등록 시 즉시 전체 전개하던 방식의 반복 일정 그룹 ULID - 신규 생성 경로에서는 더 이상 쓰이지 않음 */

    @Column(name = "recurrence_rule_id", length = 26)
    private String recurrenceRuleId; /* PlanRecurrenceRule의 회차가 실체화(수정/댓글 등으로 override)된 경우에만 세팅 */

    /* 칸반 보드 상태 - TODO | IN_PROGRESS | DONE. 기존 row에도 안전하게 컬럼이 추가되도록 DB 레벨 기본값을 명시 */
    @Column(name = "status", length = 20, nullable = false, columnDefinition = "VARCHAR(20) DEFAULT 'TODO'")
    private String status;

    /* [레거시 전용] 아래 3개 필드는 등록 시 즉시 전개하던 방식에서 주말/공휴일 회피 옵션을 쓴 회차에만 채워짐.
       공휴일 데이터가 갱신돼 회피 결과가 달라질 때 originalLocdate 기준으로 재계산하기 위해 보존한다.
       신규 규칙(PlanRecurrenceRule) 기반 회차는 회피 로직을 조회 시점에 매번 다시 계산하므로 이 3개를 채우지 않는다. */
    @Column(name = "avoid_weekend_yn", length = 1)
    private String avoidWeekendYn;

    @Column(name = "avoid_holiday_yn", length = 1)
    private String avoidHolidayYn;

    @Column(name = "adjust_direction", length = 10)
    private String adjustDirection; /* BEFORE | AFTER */

    /* 두 가지 용도로 공용 사용:
       - 레거시 회피 회차: 회피 적용 전 원래 날짜(anchor 기준 산출값)
       - 신규 규칙 override 회차: 이 row가 대체하는 규칙 상의 원래 패턴 슬롯 날짜(recurrenceRuleId와 함께 식별자 역할) */
    @Column(name = "original_locdate")
    private LocalDate originalLocdate;
}
