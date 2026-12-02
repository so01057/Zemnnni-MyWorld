package com.zemnnni.plan.domain.period.dto;

import com.zemnnni.plan.domain.period.entity.PlanPeriodMarker;
import lombok.*;

import java.time.LocalDate;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PeriodMarkerResponse {

    private String id;
    private LocalDate date;
    private String type; /* START | END */

    public static PeriodMarkerResponse of(PlanPeriodMarker marker) {
        return PeriodMarkerResponse.builder()
                .id(marker.getId())
                .date(marker.getDate())
                .type(marker.getType())
                .build();
    }
}
