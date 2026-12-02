package com.zemnnni.portfolio.domain.code.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;

@Entity
@Table(
    name = "pf_code",
    uniqueConstraints = {
        @UniqueConstraint(name = "uq_pf_code_group_code_code", columnNames = {"group_code", "code"})
    }
)
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class Code {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "group_code", length = 50, nullable = false)
    private String groupCode;

    @Column(length = 50, nullable = false)
    private String code;

    @Column(name = "code_name", length = 100, nullable = false)
    private String codeName;

    @Column(name = "sort_order", nullable = false)
    private int sortOrder;

    /* 'Y'이면 기타(직접 입력) 허용 코드 */
    @Column(name = "etc_yn", length = 1, nullable = false)
    private String etcYn;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    /* 코드별 부가 속성 JSON (예: {"loginUrl":"...", "color":"..."}) */
    @Column(name = "ext_json", columnDefinition = "TEXT")
    private String extJson;
}
