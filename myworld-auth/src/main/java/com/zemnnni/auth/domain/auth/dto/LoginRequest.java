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
    /* 로그인의 비밀번호는 문자를 가리지 않고 넉넉한 상한만 둔다. 가입 때의 검사와 다르다 */
    public static final int PASSWORD_MAX_LENGTH = 1024;

    private String loginId;
    private String password;

    /* 아이디나 비밀번호가 없거나 비었거나 공백뿐인 요청인지 */
    public boolean hasBlankField() {
        return loginId == null || loginId.isBlank() || password == null || password.isBlank();
    }

    /* 값이 비었거나, 아이디가 길이를 넘거나 제어 문자가 들었거나, 비밀번호가 상한을 넘는 요청인지 */
    public boolean hasUnusableField() {
        return hasBlankField() || !InputText.fits(loginId, LOGIN_ID_MAX_LENGTH) || !InputText.withinLength(password, PASSWORD_MAX_LENGTH);
    }
}
