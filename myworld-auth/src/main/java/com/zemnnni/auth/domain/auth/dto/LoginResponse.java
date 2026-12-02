/**
 * @작성자 : jaemin.shin
 * @파일명 : LoginResponse
 * @작성일 : 2026-06-05
 * @설명 : 사용자 로그인 성공 응답 DTO 클래스
 */
package com.zemnnni.auth.domain.auth.dto;

import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class LoginResponse {
    private String accessToken;
    private UserDetailResponse user;
    private UserPreferenceResponse preferences;
}
