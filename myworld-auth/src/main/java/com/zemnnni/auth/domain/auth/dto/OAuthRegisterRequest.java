package com.zemnnni.auth.domain.auth.dto;

import lombok.Getter;
import lombok.Setter;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthRegisterRequest
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인 후 신규 통합계정 가입 요청.
 */
@Getter
@Setter
public class OAuthRegisterRequest {
    private String token;
    private String nickname;
}
