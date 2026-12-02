/**
 * @작성자 : jaemin.shin
 * @파일명 : TechStackResponse
 * @작성일 : 2026-06-10
 * @설명 : 기술 스택 마스터 데이터 조회 응답 DTO 클래스
 */
package com.zemnnni.portfolio.domain.techstack.dto;

import com.zemnnni.portfolio.domain.techstack.entity.TechStack;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TechStackResponse {

    private String id;
    private String code;
    private String name;
    private String category;

    public static TechStackResponse of(final TechStack techStack) {
        return TechStackResponse.builder()
                .id(techStack.getId())
                .code(techStack.getCode())
                .name(techStack.getName())
                .category(techStack.getCategory())
                .build();
    }
}
