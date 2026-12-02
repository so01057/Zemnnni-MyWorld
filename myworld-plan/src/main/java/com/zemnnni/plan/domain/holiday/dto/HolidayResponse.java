package com.zemnnni.plan.domain.holiday.dto;

import com.zemnnni.plan.domain.holiday.entity.PlanHoliday;
import lombok.*;

import java.time.LocalDate;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class HolidayResponse {

    private String id;
    private LocalDate locdate;
    private String dateName;
    private String sourceType;
    private String isHoliday;

    public static HolidayResponse of(PlanHoliday holiday) {
        return HolidayResponse.builder()
                .id(holiday.getId())
                .locdate(holiday.getLocdate())
                .dateName(holiday.getDateName())
                .sourceType(holiday.getSourceType())
                .isHoliday(holiday.getIsHoliday())
                .build();
    }
}
