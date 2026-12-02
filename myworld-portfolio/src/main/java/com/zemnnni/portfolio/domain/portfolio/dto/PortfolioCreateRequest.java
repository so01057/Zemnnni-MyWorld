/**
 * @작성자 : jaemin.shin
 * @파일명 : PortfolioCreateRequest
 * @작성일 : 2026-06-05
 * @설명 : 신규 포트폴리오 생성 요청 DTO 클래스
 */
package com.zemnnni.portfolio.domain.portfolio.dto;

import lombok.*;
import lombok.Builder.Default;

import java.util.ArrayList;
import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PortfolioCreateRequest {
    private String portfolioName;
    private String subtitle;
    private String description;
    private String techStack;
    private String startDt;
    private String endDt;
    private String projectRole;
    @Default
    private List<LinkRequest> links = new ArrayList<>();
}
