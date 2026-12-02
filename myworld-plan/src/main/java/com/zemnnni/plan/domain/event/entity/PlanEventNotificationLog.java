/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanEventNotificationLog
 * @작성일 : 2026-08-13
 * @설명 : 일정(D-1) 알림 중복 발송 방지 로그 - "이 일정 + 이 수신자" 조합으로 하루 한 번만 보냈는지 추적.
 *         PlanTodoNotificationLog와 동일한 패턴.
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_event_notification_logs", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_event_notification_logs_event_user_date", columnNames = { "event_id", "user_id", "notified_date" })
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanEventNotificationLog extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "event_id", nullable = false, length = 26)
    private String eventId;

    @Column(name = "user_id", nullable = false, length = 50)
    private String userId;

    @Column(name = "notified_date", nullable = false)
    private LocalDate notifiedDate;
}
