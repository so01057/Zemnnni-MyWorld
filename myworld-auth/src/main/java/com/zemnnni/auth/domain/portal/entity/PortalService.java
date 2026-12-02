/**
 * @작성자 : jaemin.shin
 * @파일명 : PortalService
 * @작성일 : 2026-06-29
 * @설명 : zemnnni.com 서비스 디렉터리 — 포털 홈에서 표시할 서비스 목록 관리
 */
package com.zemnnni.auth.domain.portal.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "portal_services")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class PortalService extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "service_key", unique = true, nullable = false, length = 50)
    private String serviceKey; /* e.g. "invest", "portfolio" */

    @Column(nullable = false, length = 100)
    private String name;

    @Column(length = 500)
    private String description;

    @Column(nullable = false, length = 500)
    private String url;

    @Column(length = 100)
    private String icon; /* 이모지 또는 식별자 */

    @Column(length = 50)
    private String category; /* finance, dev, system, etc. */

    @Column(name = "sort_order")
    @Builder.Default
    private Integer sortOrder = 0;

    @Column(name = "visible_yn", length = 1, nullable = false)
    @Builder.Default
    private String visibleYn = "Y";

    @Column(length = 20, nullable = false)
    @Builder.Default
    private String status = "ACTIVE"; /* ACTIVE, MAINTENANCE, COMING_SOON */
}
