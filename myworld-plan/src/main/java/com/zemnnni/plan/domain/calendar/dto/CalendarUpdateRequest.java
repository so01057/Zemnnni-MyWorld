package com.zemnnni.plan.domain.calendar.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class CalendarUpdateRequest {

    private String calendarName;
    private String color;
}
