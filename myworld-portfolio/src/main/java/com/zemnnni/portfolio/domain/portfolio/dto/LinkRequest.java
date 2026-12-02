package com.zemnnni.portfolio.domain.portfolio.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class LinkRequest {
    private String linkType;
    private String linkLabel;
    private String linkUrl;
    private int sortOrder;
}
