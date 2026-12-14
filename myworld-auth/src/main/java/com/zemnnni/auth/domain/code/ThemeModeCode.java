/**
 * @작성자 : zemnnni
 * @파일명 : ThemeModeCode
 * @작성일 : 2026-12-14
 * @설명 : auth_code THEME_MODE 그룹 중 서버 로직이 이름으로 가리키는 값.
 *         선택지 목록의 원본은 코드 테이블이고, 여기에는 기본값과 darkModeYn 호환 매핑에 쓰는 값만 둔다.
 */
package com.zemnnni.auth.domain.code;

import com.zemnnni.common.util.YnUtils;

public final class ThemeModeCode {

    public static final String GROUP = "THEME_MODE";
    public static final String SYSTEM = "SYSTEM";
    public static final String LIGHT = "LIGHT";
    public static final String DARK = "DARK";

    private ThemeModeCode() {
    }

    /** 응답 호환: DARK면 Y, 그 밖(SYSTEM, LIGHT)은 N */
    public static String toDarkModeYn(final String themeModeCd) {
        return DARK.equals(themeModeCd) ? YnUtils.Y : YnUtils.N;
    }

    /** 요청 호환: darkModeYn만 온 요청은 Y면 DARK, N이면 LIGHT(사용자가 직접 끈 것으로 본다) */
    public static String fromDarkModeYn(final String darkModeYn) {
        return YnUtils.Y.equals(darkModeYn) ? DARK : LIGHT;
    }
}
