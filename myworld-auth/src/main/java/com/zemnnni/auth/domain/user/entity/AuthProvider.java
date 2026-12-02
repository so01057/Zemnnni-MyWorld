package com.zemnnni.auth.domain.user.entity;

public enum AuthProvider {
    LOCAL,   /* 이메일+비밀번호 일반 가입 */
    GOOGLE,  /* Google OAuth2 인증 가입 */
    KAKAO    /* 카카오 OAuth2 인증 가입 */
}
