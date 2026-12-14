package com.zemnnni.auth.domain.user.dto;

import com.zemnnni.auth.domain.code.ThemeModeCode;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import lombok.*;

/**
 * [UserPreferenceResponse] 글로벌 사용자 개인화 설정 응답 DTO 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserPreferenceResponse {

    private String themeModeCd;
    private String darkModeYn; /* 호환용: themeModeCd가 DARK면 Y, 아니면 N */
    private String language;
    private String accentColor;

    public static UserPreferenceResponse of(final UserPreference pref) {
        if (pref == null) {
            return null;
        }
        return UserPreferenceResponse.builder()
                .themeModeCd(pref.getThemeModeCd())
                .darkModeYn(ThemeModeCode.toDarkModeYn(pref.getThemeModeCd()))
                .language(pref.getLanguage())
                .accentColor(pref.getAccentColor())
                .build();
    }
}
