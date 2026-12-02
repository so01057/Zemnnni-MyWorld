package com.zemnnni.portfolio.domain.membership.dto;

import com.zemnnni.portfolio.domain.membership.entity.GradeMaster;
import lombok.*;


/* 등급 마스터 생성/수정 요청 DTO */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class GradeMasterRequest {

    private String gradeCode;
    private String gradeName;
    private int priority;
    private String useYn;

    public GradeMaster toEntity() {
        return GradeMaster.builder()
                .gradeCode(gradeCode)
                .gradeName(gradeName)
                .priority(priority)
                .useYn(useYn != null ? useYn : "Y")
                .build();
    }
}
