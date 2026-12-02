/**
 * @작성자 : jaemin.shin
 * @파일명 : UserCreateRequest
 * @작성일 : 2026-06-02
 * @설명 : 신규 회원 가입 요청 DTO 클래스
 */
package com.zemnnni.auth.domain.user.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserCreateRequest {
    private String loginId;
    private String password;
    private String nickname;
}
