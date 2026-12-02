/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanRecurrenceRuleAssignee
 * @작성일 : 2026-07-27
 * @설명 : 반복 규칙의 기본 담당자 템플릿(N:M) - 회차가 실체화(materialize)될 때 PlanEventAssignee로 복사된다.
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_recurrence_rule_assignees", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_recurrence_rule_assignees_rule_user", columnNames = {"rule_id", "user_id"})
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanRecurrenceRuleAssignee extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "rule_id", nullable = false, length = 26)
    private String ruleId;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;
}
