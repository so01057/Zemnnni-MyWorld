package com.zemnnni.portfolio.domain.portfolio.dto;

import com.zemnnni.portfolio.domain.portfolio.entity.PortfolioLink;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class LinkResponse {
    private String linkType;
    private String linkLabel;
    private String linkUrl;
    private int sortOrder;

    public static LinkResponse of(final PortfolioLink link) {
        return LinkResponse.builder()
                .linkType(link.getLinkType())
                .linkLabel(link.getLinkLabel())
                .linkUrl(link.getLinkUrl())
                .sortOrder(link.getSortOrder())
                .build();
    }
}
