package com.zemnnni.portfolio.domain.membership.dto;

import com.zemnnni.portfolio.domain.membership.entity.GradeMaster;
import lombok.*;

import java.time.LocalDateTime;

/* 등급 마스터 응답 DTO */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class GradeMasterResponse {

    private String gradeCode;
    private String gradeName;
    private int priority;
    private String useYn;
    private LocalDateTime createDt;
    private LocalDateTime modifyDt;

    public static GradeMasterResponse from(GradeMaster g) {
        return GradeMasterResponse.builder()
                .gradeCode(g.getGradeCode())
                .gradeName(g.getGradeName())
                .priority(g.getPriority())
                .useYn(g.getUseYn())
                .createDt(g.getCreateDt())
                .modifyDt(g.getModifyDt())
                .build();
    }
}
