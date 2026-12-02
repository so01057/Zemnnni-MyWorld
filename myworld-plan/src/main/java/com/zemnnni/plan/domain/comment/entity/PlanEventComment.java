/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanEventComment
 * @작성일 : 2026-07-03
 * @설명 : 일정에 남기는 댓글(메모) 엔티티
 */
package com.zemnnni.plan.domain.comment.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_event_comments")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanEventComment extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "event_id", nullable = false, length = 26)
    private String eventId;

    @Column(nullable = false, length = 1000)
    private String content;
}
