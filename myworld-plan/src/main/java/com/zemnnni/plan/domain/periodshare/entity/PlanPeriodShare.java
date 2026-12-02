/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanPeriodShare
 * @작성일 : 2026-07-22
 * @설명 : 생리 주기 기록을 캘린더와 무관하게 딱 한 명(보호자 등)에게만 1:1로 공유하기 위한 연결.
 *         owner가 코드를 발급하면 viewerId는 null(대기 상태)이고, 상대가 코드를 입력해 redeem하면
 *         viewerId가 채워지고 inviteCode는 재사용 방지를 위해 비운다. 한 owner가 여러 명과 동시에
 *         독립적으로 연결될 수 있다(연결마다 별도 행).
 */
package com.zemnnni.plan.domain.periodshare.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pl_period_shares")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanPeriodShare extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "owner_id", nullable = false, length = 26)
    private String ownerId; /* 생리 기록의 실제 주인 */

    @Column(name = "viewer_id", length = 26)
    private String viewerId; /* 코드를 입력해 연결된 상대 - 대기 상태(미연결)면 null */

    @Column(name = "invite_code", length = 20)
    private String inviteCode; /* 미연결 상태에서만 값이 있음 - 연결되면 재사용 방지 위해 null로 비움 */

    @Column(length = 50)
    private String label; /* owner가 이 연결에 지정한 표시명 - 미설정 시 상대에게 계정 닉네임이 보임 */

    @Column(name = "use_yn", nullable = false, length = 1)
    private String useYn; /* 연결 해지/코드 취소 시 N */
}
