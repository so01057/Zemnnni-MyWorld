/**
 * @작성자 : jaemin.shin
 * @파일명 : LoginRequest
 * @작성일 : 2026-06-05
 * @설명 : 사용자 로그인 요청 DTO 클래스
 */
package com.zemnnni.auth.domain.auth.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class LoginRequest {
    private String loginId;
    private String password;
}
