/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanTodoNotificationLog
 * @작성일 : 2026-07-28
 * @설명 : 할 일 마감일 알림 중복 발송 방지 로그 - "이 할 일 + 이 담당자" 조합으로 하루 한 번만 보냈는지 추적.
 *         담당자별 알림 발송 시각(PlanUserSetting.notificationTime)이 서로 다를 수 있어
 *         할 일 하나에 플래그 하나만 두면 안 되고 반드시 (todoId, userId) 조합으로 관리해야 한다.
 */
package com.zemnnni.plan.domain.todo.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_todo_notification_logs", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_todo_notification_logs_todo_user_date", columnNames = { "todo_id", "user_id", "notified_date" })
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanTodoNotificationLog extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "todo_id", nullable = false, length = 26)
    private String todoId;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(name = "notified_date", nullable = false)
    private LocalDate notifiedDate;
}
