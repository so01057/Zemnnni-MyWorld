package com.zemnnni.auth.domain.auth.dto;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingResponse
 * @작성일 : 2026-10-24
 * @설명 : 소셜 로그인 후 확인·가입 화면에 보여 줄 대기 정보. email은 가린 값.
 *
 *        @param status "existing"(연결된 통합계정 있음), "new"(신규 가입 필요), "link"(같은 이메일의 통합계정에 이을지 확인 필요)
 */
public record OAuthPendingResponse(String status, String provider, String email, String nickname) {
}
