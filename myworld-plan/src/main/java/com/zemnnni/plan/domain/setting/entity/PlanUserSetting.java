/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanUserSetting
 * @작성일 : 2026-07-20
 * @설명 : 사용자별 캘린더 개인화 설정(표시 토글, 생리 주기 수동값) - 사용자당 1행
 */
package com.zemnnni.plan.domain.setting.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalTime;

@Entity
@Table(name = "pl_user_settings", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_user_settings_user_id", columnNames = { "user_id" })
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanUserSetting extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", nullable = false, length = 50)
    private String userId;

    @Column(name = "show_holidays_yn", nullable = false, length = 1)
    private String showHolidaysYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */

    @Column(name = "show_anniversaries_yn", nullable = false, length = 1)
    private String showAnniversariesYn;

    @Column(name = "show_period_yn", nullable = false, length = 1)
    private String showPeriodYn;

    @Column(name = "default_cycle_length")
    private Integer defaultCycleLength; /* null이면 최근 기록 평균으로 자동 계산(AVERAGE 모드) - 값이 있으면 항상 이 값을 고정 주기로 사용(FIXED 모드) */

    @Column(name = "history_cycle_count")
    private Integer historyCycleCount; /* AVERAGE 모드에서 평균 낼 때 사용할 "최근 N주기" 개수 - null이면 기본값(6) 사용 */

    @Column(name = "notification_time")
    private LocalTime notificationTime; /* 할 일 마감일 알림을 보낼 시각 - null이면 09:00 기본값 */

    @Column(name = "due_date_notification_yn", length = 1)
    private String dueDateNotificationYn; /* 마감일 알림 켜짐/꺼짐 - null이면 Y(켜짐) 기본값 */
}
