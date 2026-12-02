package com.zemnnni.auth.domain.auth.dto;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthConnectionResponse
 * @작성일 : 2026-10-24
 * @설명 : 내 소셜 계정 연동 현황 한 건.
 */
public record OAuthConnectionResponse(String provider, String email) {
}
