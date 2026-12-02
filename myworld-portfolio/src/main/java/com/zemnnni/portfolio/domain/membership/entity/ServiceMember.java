package com.zemnnni.portfolio.domain.membership.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

/* 포트폴리오 서비스 정회원 엔티티 */
@Entity
@Table(name = "pf_service_member")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ServiceMember {

    @Id
    @Column(length = 26)
    private String userId;

    @Column(length = 1, nullable = false)
    private String status;

    /* pf_grade_master.grade_code 참조 — 기본값 MEMBER (가장 낮은 등급) */
    @Column(length = 20, nullable = false)
    @Builder.Default
    private String grade = "MEMBER";

    @Column(name = "creator", length = 50)
    private String creator;

    @Column(name = "join_dt", nullable = false)
    private LocalDateTime joinDt;

    @Column(name = "modifier", length = 50)
    private String modifier;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
