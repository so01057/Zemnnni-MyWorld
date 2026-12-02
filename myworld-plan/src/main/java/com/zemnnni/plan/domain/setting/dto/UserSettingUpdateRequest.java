package com.zemnnni.plan.domain.setting.dto;

import lombok.*;

import java.time.LocalTime;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class UserSettingUpdateRequest {

    private String showHolidaysYn;
    private String showAnniversariesYn;
    private String showPeriodYn;
    private Integer defaultCycleLength; /* null 전달 시 자동 계산(AVERAGE)으로 되돌림, 값 지정 시 FIXED 모드 */
    private Integer historyCycleCount; /* AVERAGE 모드에서 평균 낼 "최근 N주기" 개수 - null 전달 시 기본값(6)으로 되돌림 */
    private LocalTime notificationTime; /* 할 일 마감일 알림을 보낼 시각 - null 전달 시 09:00 기본값으로 되돌림 */
    private String dueDateNotificationYn; /* 마감일 알림 켜짐/꺼짐 - null 전달 시 Y(켜짐)로 되돌림 */
}
