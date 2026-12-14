package com.zemnnni.auth.domain.user.dto;

import lombok.*;

/**
 * [UserPreferenceUpdateRequest] 글로벌 사용자 설정 갱신 요청 DTO 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserPreferenceUpdateRequest {

    private String darkModeYn; /* 호환용: themeModeCd가 함께 오면 무시한다 */
    private String language;
    private String accentColor;
    private String themeModeCd; /* SYSTEM, LIGHT, DARK */
}
