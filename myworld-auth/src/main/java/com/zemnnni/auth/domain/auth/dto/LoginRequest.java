/**
 * @작성자 : jaemin.shin
 * @파일명 : LoginRequest
 * @작성일 : 2026-06-05
 * @설명 : 사용자 로그인 요청 DTO 클래스
 */
package com.zemnnni.auth.domain.auth.dto;

import com.zemnnni.auth.global.validation.InputText;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class LoginRequest {

    public static final int LOGIN_ID_MAX_LENGTH = 50;
    public static final int PASSWORD_MAX_LENGTH = 200;

    private String loginId;
    private String password;

    /* 아이디나 비밀번호가 없거나 비었거나 공백뿐인 요청인지 */
    public boolean hasBlankField() {
        return loginId == null || loginId.isBlank() || password == null || password.isBlank();
    }

    /* 값이 비었거나, 길이가 넘거나, 제어 문자가 든 요청인지 */
    public boolean hasUnusableField() {
        return hasBlankField() || !InputText.fits(loginId, LOGIN_ID_MAX_LENGTH) || !InputText.fits(password, PASSWORD_MAX_LENGTH);
    }
}
