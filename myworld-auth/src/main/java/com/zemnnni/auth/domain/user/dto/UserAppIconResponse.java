package com.zemnnni.auth.domain.user.dto;

import lombok.*;

/**
 * [UserAppIconResponse] 사용자 커스텀 앱 아이콘 조회/업로드 응답 DTO 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserAppIconResponse {

    private String appKey;
    private boolean uploaded;
    private String iconUrl192;
    private String iconUrl512;
    private String iconUrl180;
}
