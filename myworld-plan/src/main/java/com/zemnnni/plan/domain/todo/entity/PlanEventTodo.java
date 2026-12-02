/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanEventTodo
 * @작성일 : 2026-07-27
 * @설명 : 일정 하나에 딸린 세부 할 일(체크리스트) 항목 엔티티
 */
package com.zemnnni.plan.domain.todo.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_event_todos")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanEventTodo extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "event_id", nullable = false, length = 26)
    private String eventId;

    @Column(nullable = false, length = 500)
    private String content;

    @Column(name = "done_yn", length = 1, nullable = false)
    private String doneYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */

    @Column(name = "sort_order", nullable = false)
    private Integer sortOrder;

    @Column(name = "due_date")
    private LocalDate dueDate; /* 마감일 - 없어도 됨(단순 체크리스트 항목) */
}
