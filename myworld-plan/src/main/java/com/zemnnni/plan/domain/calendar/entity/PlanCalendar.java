/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanCalendar
 * @작성일 : 2026-07-03
 * @설명 : 여러 회원이 함께 보는 공유 캘린더 엔티티
 */
package com.zemnnni.plan.domain.calendar.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_calendars")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanCalendar extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "calendar_name", nullable = false, length = 100)
    private String calendarName;

    @Column(nullable = false, length = 20)
    private String color; /* HEX 색상 (예: #3172E0) */

    @Column(name = "owner_id", nullable = false, length = 26)
    private String ownerId; /* 최초 생성자 회원 ID (ULID) */

    @Column(name = "invite_code", nullable = false, length = 12, unique = true)
    private String inviteCode; /* 초대 참여용 짧은 공유 코드 */

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */
}
