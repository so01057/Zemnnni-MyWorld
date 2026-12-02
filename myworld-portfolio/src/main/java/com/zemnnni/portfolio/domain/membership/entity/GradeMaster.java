package com.zemnnni.portfolio.domain.membership.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

/* 포트폴리오 서비스 등급 마스터 — 관리자가 자유롭게 생성/수정하는 등급 정의 */
@Entity
@Table(name = "pf_grade_master")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class GradeMaster extends BaseEntity {

    @Id
    @Column(name = "grade_code", length = 20)
    private String gradeCode;

    @Column(name = "grade_name", length = 50, nullable = false)
    private String gradeName;

    /* 높을수록 상위 등급 (예: MEMBER=1, VIP=10, GOLD=20) */
    @Column(nullable = false)
    private int priority;

    @Column(name = "use_yn", length = 1, nullable = false)
    @Builder.Default
    private String useYn = "Y";

    /* Persistable(BaseEntity): PK는 등급 코드 */
    @Override
    public String getId() {
        return gradeCode;
    }
}
