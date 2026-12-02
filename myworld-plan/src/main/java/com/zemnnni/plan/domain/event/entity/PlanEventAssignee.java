/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanEventAssignee
 * @작성일 : 2026-07-24
 * @설명 : 일정 하나에 여러 명을 담당자로 지정할 수 있도록 한 매핑 엔티티(N:M) -
 *         기존 PlanEvent.assigneeUserId(단일 문자열 컬럼)를 대체한다.
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_event_assignees", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_event_assignees_event_user", columnNames = {"event_id", "user_id"})
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanEventAssignee extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "event_id", nullable = false, length = 26)
    private String eventId;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;
}
