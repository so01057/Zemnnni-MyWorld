/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanPeriodMarker
 * @작성일 : 2026-07-21
 * @설명 : 생리 시작/종료를 각각 독립된 단일 날짜 마커로 기록 - 개인 데이터, 캘린더 공유 대상 아님.
 *         두 마커 사이의 간격은 저장되지 않고 조회 시점에 계산만 된다.
 */
package com.zemnnni.plan.domain.period.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_period_markers")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanPeriodMarker extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(nullable = false)
    private LocalDate date;

    @Column(nullable = false, length = 10)
    private String type; /* START | END */

    @Column(name = "use_yn", nullable = false, length = 1)
    private String useYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */
}
