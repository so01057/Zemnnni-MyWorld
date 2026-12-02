package com.zemnnni.portfolio.domain.portfolio.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;

@Entity
@Table(name = "pf_portfolio_link")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class PortfolioLink {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "portfolio_id", nullable = false, length = 26)
    private String portfolioId;

    @Column(name = "link_type", nullable = false, length = 50)
    private String linkType; /* LINK_TYPE 코드 (예: GITHUB, DEPLOY, ETC) */

    @Column(name = "link_label", nullable = false, length = 100)
    private String linkLabel; /* 표시명 (기타 선택 시 사용자 직접 입력) */

    @Column(name = "link_url", nullable = false, length = 500)
    private String linkUrl;

    @Column(name = "sort_order", nullable = false)
    private int sortOrder;
}
