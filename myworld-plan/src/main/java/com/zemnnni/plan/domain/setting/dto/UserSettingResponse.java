package com.zemnnni.plan.domain.setting.dto;

import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import lombok.*;

import java.time.LocalTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserSettingResponse {

    private String showHolidaysYn;
    private String showAnniversariesYn;
    private String showPeriodYn;
    private Integer defaultCycleLength;
    private Integer historyCycleCount;
    private LocalTime notificationTime;
    private String dueDateNotificationYn;

    public static UserSettingResponse of(PlanUserSetting setting) {
        return UserSettingResponse.builder()
                .showHolidaysYn(setting.getShowHolidaysYn())
                .showAnniversariesYn(setting.getShowAnniversariesYn())
                .showPeriodYn(setting.getShowPeriodYn())
                .defaultCycleLength(setting.getDefaultCycleLength())
                .historyCycleCount(setting.getHistoryCycleCount())
                .notificationTime(setting.getNotificationTime() != null ? setting.getNotificationTime() : LocalTime.of(9, 0))
                .dueDateNotificationYn(YnUtils.isN(setting.getDueDateNotificationYn()) ? YnUtils.N : YnUtils.Y)
                .build();
    }

    /* 설정 행이 아직 없는 사용자를 위한 기본값 - 표시 토글은 전부 켠 상태, 주기는 자동 계산, 알림은 09:00 켜짐 */
    public static UserSettingResponse defaults() {
        return UserSettingResponse.builder()
                .showHolidaysYn(YnUtils.Y)
                .showAnniversariesYn(YnUtils.Y)
                .showPeriodYn(YnUtils.Y)
                .defaultCycleLength(null)
                .historyCycleCount(null)
                .notificationTime(LocalTime.of(9, 0))
                .dueDateNotificationYn(YnUtils.Y)
                .build();
    }
}
