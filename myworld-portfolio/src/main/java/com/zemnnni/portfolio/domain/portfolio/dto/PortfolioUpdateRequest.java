/**
 * @작성자 : jaemin.shin
 * @파일명 : PortfolioUpdateRequest
 * @작성일 : 2026-06-05
 * @설명 : 기존 포트폴리오 정보 수정 요청 DTO 클래스
 */
package com.zemnnni.portfolio.domain.portfolio.dto;

import lombok.*;

import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PortfolioUpdateRequest {
    private String portfolioName;
    private String subtitle;
    private String description;
    private String techStack;
    private String startDt;
    private String endDt;
    private String projectRole;
    private List<LinkRequest> links; /* null이면 링크 변경 없음 */
    private String useYn;
}
