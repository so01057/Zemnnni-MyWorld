package com.zemnnni.plan.domain.period.dto;

import lombok.*;

import java.time.LocalDate;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class PeriodMarkerCreateRequest {

    private LocalDate date;
    private String type; /* START | END */
}
