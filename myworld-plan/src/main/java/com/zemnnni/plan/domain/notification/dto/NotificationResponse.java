package com.zemnnni.plan.domain.notification.dto;

import com.zemnnni.plan.domain.notification.entity.PlanNotification;
import lombok.*;

import java.time.LocalDateTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class NotificationResponse {

    private String id;
    private String title;
    private String body;
    private String eventId;
    private String readYn;
    private LocalDateTime createDt;

    public static NotificationResponse of(PlanNotification notification) {
        return NotificationResponse.builder()
                .id(notification.getId())
                .title(notification.getTitle())
                .body(notification.getBody())
                .eventId(notification.getEventId())
                .readYn(notification.getReadYn())
                .createDt(notification.getCreateDt())
                .build();
    }
}
