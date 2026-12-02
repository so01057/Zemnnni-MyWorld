/**
 * @작성자 : jaemin.shin
 * @파일명 : Portfolio
 * @작성일 : 2026-06-02
 * @설명 : 주식 포트폴리오 정보를 관리하는 도메인 핵심 엔티티 객체
 */
package com.zemnnni.portfolio.domain.portfolio.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "pf_portfolios")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class Portfolio extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK 적용 */

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId; /* VARCHAR(26) - 소유자 회원 ID (ULID) 적용 */

    @Column(name = "portfolio_name", nullable = false, length = 100)
    private String portfolioName;

    @Column(length = 1000)
    private String description; /* 프로젝트 상세 설명 */

    @Column(name = "tech_stack", length = 500)
    private String techStack; /* 사용 기술 스택 */

    @Column(name = "start_dt", length = 10)
    private String startDt; /* 프로젝트 시작일 (yyyy-MM-dd) */

    @Column(name = "end_dt", length = 10)
    private String endDt; /* 프로젝트 종료일 (yyyy-MM-dd) */

    @Column(name = "project_role", length = 500)
    private String projectRole; /* 본인 역할 및 기여 내용 */

    @Column(length = 200)
    private String subtitle; /* 프로젝트 부제 */

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */
}
