/**
 * @작성자 : jaemin.shin
 * @파일명 : PlanHoliday
 * @작성일 : 2026-07-20
 * @설명 : 공공데이터포탈 특일 정보(공휴일/국경일/기념일) 동기화 결과 저장 엔티티
 */
package com.zemnnni.plan.domain.holiday.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;
import lombok.experimental.SuperBuilder;

import java.time.LocalDate;

@Entity
@Table(name = "pl_holidays", uniqueConstraints = {
        @UniqueConstraint(name = "uq_pl_holidays_locdate_source_name",
                columnNames = { "locdate", "source_type", "date_name" })
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PlanHoliday extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(nullable = false)
    private LocalDate locdate;

    @Column(name = "date_name", nullable = false, length = 200)
    private String dateName;

    /* REST_DE(공휴일) | HOLI_DE(국경일) | ANNIVERSARY(기념일) - 한국천문연구원 특일 정보 오퍼레이션 구분 */
    @Column(name = "source_type", nullable = false, length = 20)
    private String sourceType;

    @Column(name = "is_holiday", nullable = false, length = 1)
    private String isHoliday; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */

    @Column(name = "use_yn", nullable = false, length = 1)
    private String useYn; /* Boolean 배제: VARCHAR(1) Y/N 규칙 적용 */
}
