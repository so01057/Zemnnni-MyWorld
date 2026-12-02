package com.zemnnni.auth.domain.portal.dto;

import lombok.Getter;
import lombok.Setter;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceRequest
 * @작성일 : 2026-10-24
 * @설명 : 포털 서비스 등록·수정 요청. 수정 시 null인 필드는 바꾸지 않는다. 등록 시 serviceKey·name·url은 필수, visibleYn 기본 "Y", status 기본 "ACTIVE", sortOrder 기본 0.
 */
@Getter
@Setter
public class PortalServiceRequest {
    private String serviceKey;
    private String name;
    private String description;
    private String url;
    private String icon;
    private String category;
    private Integer sortOrder;
    private String visibleYn;
    private String status;
}
