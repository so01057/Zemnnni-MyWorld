/**
 * @작성자 : jaemin.shin
 * @파일명 : AccessPolicyRequest
 * @작성일 : 2026-06-15
 * @설명 : 접근 정책 생성/수정 요청 DTO
 */
package com.zemnnni.invest.domain.membership.dto;

import com.zemnnni.common.membership.AccessLevel;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.invest.domain.membership.entity.AccessPolicy;
import lombok.*;


/* 접근 정책 생성/수정 요청 DTO */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class AccessPolicyRequest {

    private String pathPattern;
    private String httpMethod;
    private AccessLevel accessLevel;
    private String requiredGrade;
    private String description;
    private String useYn;
    private int sortOrder;

    public AccessPolicy toEntity() {
        return AccessPolicy.builder()
                .policyId(UlidUtils.generate())
                .pathPattern(pathPattern)
                .httpMethod(httpMethod != null ? httpMethod : "ANY")
                .accessLevel(accessLevel)
                .requiredGrade(requiredGrade)
                .description(description)
                .useYn(useYn != null ? useYn : YnUtils.Y)
                .sortOrder(sortOrder)
                .build();
    }
}
