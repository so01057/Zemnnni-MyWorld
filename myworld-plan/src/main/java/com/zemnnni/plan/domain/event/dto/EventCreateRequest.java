package com.zemnnni.plan.domain.event.dto;

import lombok.*;

import java.time.LocalDateTime;
import java.util.List;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class EventCreateRequest {

    private String calendarId;
    private String title;
    private String memo;
    private LocalDateTime startDt;
    private LocalDateTime endDt;
    private String allDayYn;
    private String color;
    private List<String> assigneeUserIds;
}
