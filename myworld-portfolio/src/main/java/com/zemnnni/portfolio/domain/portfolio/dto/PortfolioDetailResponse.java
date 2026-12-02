/**
 * @작성자 : jaemin.shin
 * @파일명 : PortfolioDetailResponse
 * @작성일 : 2026-06-05
 * @설명 : 포트폴리오 단건 상세 정보 조회 응답 DTO 클래스 (Thin Client 포맷팅 완료)
 */
package com.zemnnni.portfolio.domain.portfolio.dto;

import com.zemnnni.portfolio.domain.portfolio.entity.Portfolio;
import lombok.*;

import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PortfolioDetailResponse {

    private String id;
    private String userId;
    private String portfolioName;
    private String subtitle;
    private String description;
    private String techStack;
    private String startDt;
    private String endDt;
    private String projectRole;
    private List<LinkResponse> links;
    private String useYn;
    private String formattedCreateDt;

    public static PortfolioDetailResponse of(final Portfolio portfolio, final List<LinkResponse> links) {
        if (portfolio == null) {
            return null;
        }
        final String formattedDate = portfolio.getCreateDt() != null
                ? portfolio.getCreateDt().format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"))
                : "";
        return PortfolioDetailResponse.builder()
                .id(portfolio.getId())
                .userId(portfolio.getUserId())
                .portfolioName(portfolio.getPortfolioName())
                .subtitle(portfolio.getSubtitle())
                .description(portfolio.getDescription())
                .techStack(portfolio.getTechStack())
                .startDt(portfolio.getStartDt())
                .endDt(portfolio.getEndDt())
                .projectRole(portfolio.getProjectRole())
                .links(links != null ? links : new ArrayList<>())
                .useYn(portfolio.getUseYn())
                .formattedCreateDt(formattedDate)
                .build();
    }
}
