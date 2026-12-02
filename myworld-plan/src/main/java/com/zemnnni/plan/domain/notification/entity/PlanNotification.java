/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanNotification
 * @작성일 : 2026-07-28
 * @설명 : 헤더 알림 센터에 쌓이는 인앱 알림 로그 - 푸시 구독 여부와 무관하게 항상 기록된다
 */
package com.zemnnni.plan.domain.notification.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_notifications")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanNotification extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", nullable = false, length = 50)
    private String userId;

    @Column(nullable = false, length = 200)
    private String title;

    @Column(nullable = false, length = 500)
    private String body;

    @Column(name = "event_id", length = 60)
    private String eventId; /* 알림을 눌렀을 때 열어줄 원본 일정 - 가상 회차 합성 ID(~포함)도 그대로 저장되므로 길이 여유 있게 */

    @Column(name = "read_yn", length = 1, nullable = false)
    private String readYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */
}
