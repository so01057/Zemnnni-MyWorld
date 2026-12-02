/**
 * @작성자 : jaemin.shin
 * @파일명 : TechStack
 * @작성일 : 2026-06-10
 * @설명 : 기술 스택 마스터 데이터 엔티티
 */
package com.zemnnni.portfolio.domain.techstack.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;

@Entity
@Table(name = "pf_tech_stacks")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TechStack {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(length = 50, nullable = false, unique = true)
    private String code; /* 기술 스택 고유 코드 (예: react, spring-boot) */

    @Column(length = 100, nullable = false)
    private String name; /* 기술 스택 표시명 (예: React, Spring Boot) */

    @Column(length = 50)
    private String category; /* 분류 (예: Frontend, Backend, Database, DevOps) */

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 */
}
