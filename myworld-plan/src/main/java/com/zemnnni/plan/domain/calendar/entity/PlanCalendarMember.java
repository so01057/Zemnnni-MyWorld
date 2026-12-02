/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanCalendarMember
 * @작성일 : 2026-07-03
 * @설명 : 공유 캘린더에 소속된 회원 매핑 엔티티
 */
package com.zemnnni.plan.domain.calendar.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_calendar_members", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_calendar_members_calendar_user", columnNames = {"calendar_id", "user_id"})
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanCalendarMember extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "calendar_id", nullable = false, length = 26)
    private String calendarId;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(name = "member_role", nullable = false, length = 20)
    private String memberRole; /* OWNER | MEMBER */

    @Column(length = 50)
    private String nickname; /* 이 캘린더 안에서만 통용되는 별명 - 본인이 직접 설정, 미설정 시 null */

    @Column(length = 20)
    private String color; /* 이 캘린더 안에서 이 멤버를 나타내는 색 - 가입 시 팔레트에서 자동 배정 */
}
