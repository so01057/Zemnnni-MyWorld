package com.zemnnni.auth.domain.portal.dto;

import com.zemnnni.auth.domain.portal.entity.PortalService;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceResponse
 * @작성일 : 2026-10-24
 * @설명 : 포털 서비스 디렉터리 항목 응답. 홈·관리 화면이 쓰는 필드만 내린다.
 */
public record PortalServiceResponse(
        String id,
        String serviceKey,
        String name,
        String description,
        String url,
        String icon,
        String category,
        Integer sortOrder,
        String visibleYn,
        String status
) {
    public static PortalServiceResponse from(final PortalService service) {
        return new PortalServiceResponse(service.getId(), service.getServiceKey(), service.getName(), service.getDescription(),
                service.getUrl(), service.getIcon(), service.getCategory(), service.getSortOrder(), service.getVisibleYn(),
                service.getStatus());
    }
}
