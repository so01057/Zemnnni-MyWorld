/**
 * @작성자 : jaemin.shin
 * @파일명 : AccessPolicy
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 접근 정책 엔티티
 */
package com.zemnnni.invest.domain.membership.entity;

import com.zemnnni.common.membership.AccessLevel;
import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

/* 접근 정책 엔티티 — 관리자 메뉴에서 설정 */
@Entity
@Table(name = "inv_access_policy")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class AccessPolicy extends BaseEntity {

    @Id
    @Column(length = 26)
    private String policyId;

    @Column(name = "path_pattern", length = 500, nullable = false)
    private String pathPattern;

    @Column(name = "http_method", length = 10, nullable = false)
    private String httpMethod;

    @Enumerated(EnumType.STRING)
    @Column(name = "access_level", length = 30, nullable = false)
    private AccessLevel accessLevel;

    /* SERVICE_GRADE 레벨일 때 요구되는 최소 grade_code (nullable) */
    @Column(name = "required_grade", length = 20)
    private String requiredGrade;

    @Column(length = 500)
    private String description;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    @Column(name = "sort_order", nullable = false)
    private int sortOrder;

    /* Persistable(BaseEntity): PK는 정책 ID */
    @Override
    public String getId() {
        return policyId;
    }
}
