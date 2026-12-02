/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanPushSubscription
 * @작성일 : 2026-07-28
 * @설명 : 브라우저 웹 푸시(Web Push) 구독 정보 - 기기/브라우저 하나당 1행(endpoint 기준)
 */
package com.zemnnni.plan.domain.push.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_push_subscriptions", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_push_subscriptions_endpoint", columnNames = { "endpoint" })
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanPushSubscription extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(nullable = false, length = 1000)
    private String endpoint;

    @Column(name = "p256dh_key", nullable = false, length = 500)
    private String p256dhKey;

    @Column(name = "auth_key", nullable = false, length = 200)
    private String authKey;
}
