/**
 * @작성자 : jaemin.shin
 * @파일명 : Role
 * @작성일 : 2026-06-02
 * @설명 : 권한 등급 도메인 핵심 엔티티 객체
 */
package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "auth_roles")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class Role extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "role_name", unique = true, nullable = false, length = 50)
    private String roleName; /* ROLE_USER, ROLE_ADMIN */

    @Column(name = "description", length = 100)
    private String description;
}
