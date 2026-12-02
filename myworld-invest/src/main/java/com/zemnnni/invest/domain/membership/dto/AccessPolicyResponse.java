/**
 * @작성자 : jaemin.shin
 * @파일명 : AccessPolicyResponse
 * @작성일 : 2026-06-15
 * @설명 : 접근 정책 응답 DTO
 */
package com.zemnnni.invest.domain.membership.dto;

import com.zemnnni.common.membership.AccessLevel;
import com.zemnnni.invest.domain.membership.entity.AccessPolicy;
import lombok.*;

import java.time.LocalDateTime;

/* 접근 정책 응답 DTO */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class AccessPolicyResponse {

    private String policyId;
    private String pathPattern;
    private String httpMethod;
    private AccessLevel accessLevel;
    private String requiredGrade;
    private String description;
    private String useYn;
    private int sortOrder;
    private LocalDateTime createDt;
    private LocalDateTime modifyDt;

    public static AccessPolicyResponse from(AccessPolicy p) {
        return AccessPolicyResponse.builder()
                .policyId(p.getPolicyId())
                .pathPattern(p.getPathPattern())
                .httpMethod(p.getHttpMethod())
                .accessLevel(p.getAccessLevel())
                .requiredGrade(p.getRequiredGrade())
                .description(p.getDescription())
                .useYn(p.getUseYn())
                .sortOrder(p.getSortOrder())
                .createDt(p.getCreateDt())
                .modifyDt(p.getModifyDt())
                .build();
    }
}
