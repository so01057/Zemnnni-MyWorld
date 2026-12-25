package com.zemnnni.auth.global.config;

import com.zemnnni.auth.domain.auth.oauth2.OAuthProviderRegistry;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.oauth2.client.registration.ClientRegistration;
import org.springframework.security.oauth2.core.AuthorizationGrantType;
import org.springframework.security.oauth2.core.ClientAuthenticationMethod;
import org.springframework.security.oauth2.core.oidc.IdTokenClaimNames;

import java.util.ArrayList;
import java.util.List;

/**
 * OAuth2 소셜 로그인 클라이언트 등록 설정.
 * env 변수에 실제 값이 있는 provider 만 등록 — 빈 키는 무시.
 */
@Configuration
public class OAuth2Config {

    @Value("${oauth2.google.client-id:}")       private String googleClientId;
    @Value("${oauth2.google.client-secret:}")    private String googleClientSecret;
    @Value("${oauth2.kakao.client-id:}")         private String kakaoClientId;
    @Value("${oauth2.kakao.client-secret:}")     private String kakaoClientSecret;
    @Value("${oauth2.redirect-base-url:https://api.zemnnni.com}") private String redirectBaseUrl;

    @Bean
    public OAuthProviderRegistry clientRegistrationRepository() {
        List<ClientRegistration> registrations = new ArrayList<>();

        if (!googleClientId.isBlank() && !googleClientSecret.isBlank()) {
            registrations.add(googleRegistration());
        }
        if (!kakaoClientId.isBlank() && !kakaoClientSecret.isBlank()) {
            registrations.add(kakaoRegistration());
        }

        /* 켜진 제공자가 없으면 빈 목록이다. 그때 소셜 로그인을 시작하는 요청은 DisabledOAuthProviderFilter가 돌려보낸다 */
        return new OAuthProviderRegistry(registrations);
    }

    private ClientRegistration googleRegistration() {
        return ClientRegistration.withRegistrationId("google")
            .clientId(googleClientId)
            .clientSecret(googleClientSecret)
            .clientAuthenticationMethod(ClientAuthenticationMethod.CLIENT_SECRET_BASIC)
            .authorizationGrantType(AuthorizationGrantType.AUTHORIZATION_CODE)
            .redirectUri(redirectBaseUrl + "/login/oauth2/code/google")
            .scope("email", "profile")
            .authorizationUri("https://accounts.google.com/o/oauth2/v2/auth")
            .tokenUri("https://www.googleapis.com/oauth2/v4/token")
            .userInfoUri("https://www.googleapis.com/oauth2/v3/userinfo")
            .userNameAttributeName(IdTokenClaimNames.SUB)
            .jwkSetUri("https://www.googleapis.com/oauth2/v3/certs")
            .clientName("Google")
            .build();
    }

    private ClientRegistration kakaoRegistration() {
        return ClientRegistration.withRegistrationId("kakao")
            .clientId(kakaoClientId)
            .clientSecret(kakaoClientSecret)
            .clientAuthenticationMethod(ClientAuthenticationMethod.CLIENT_SECRET_POST)
            .authorizationGrantType(AuthorizationGrantType.AUTHORIZATION_CODE)
            .redirectUri(redirectBaseUrl + "/login/oauth2/code/kakao")
            .scope("profile_nickname", "account_email")
            .authorizationUri("https://kauth.kakao.com/oauth/authorize")
            .tokenUri("https://kauth.kakao.com/oauth/token")
            .userInfoUri("https://kapi.kakao.com/v2/user/me")
            .userNameAttributeName("id")
            .clientName("Kakao")
            .build();
    }
}
