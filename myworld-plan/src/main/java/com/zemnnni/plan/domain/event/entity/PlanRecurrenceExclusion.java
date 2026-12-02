/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanRecurrenceExclusion
 * @작성일 : 2026-07-27
 * @설명 : 반복 규칙에서 "이 회차만 삭제"로 제외된 날짜. 규칙 전개 시 이 테이블에 있는 날짜는 건너뛴다.
 */
package com.zemnnni.plan.domain.event.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_recurrence_exclusions", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_recurrence_exclusions_rule_date", columnNames = {"rule_id", "excluded_date"})
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanRecurrenceExclusion extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "rule_id", nullable = false, length = 26)
    private String ruleId;

    @Column(name = "excluded_date", nullable = false)
    private LocalDate excludedDate;
}
