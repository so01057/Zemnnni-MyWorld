/**
 * @작성자 : jaemin.shin
 * @파일명 : UserRole
 * @작성일 : 2026-06-02
 * @설명 : 회원과 권한 등급을 다대다(N:M)로 조인 맵핑하는 징검다리 매핑 엔티티
 */
package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
/* 복합 유니크 제약조건 이름(uq_user_roles_user_id_role_id) 명시 표준 준수 */
@Table(
    name = "auth_user_roles",
    uniqueConstraints = {
        @UniqueConstraint(
            name = "uq_auth_user_roles_user_id_role_id",
            columnNames = {"user_id", "role_id"}
        )
    }
)
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class UserRole extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - 단일 인조키(ULID) PK 적용 */

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId; /* VARCHAR(26) - 외래키 역할의 매핑 필드 */

    @Column(name = "role_id", nullable = false, length = 26)
    private String roleId; /* VARCHAR(26) - 외래키 역할의 매핑 필드 */
}
