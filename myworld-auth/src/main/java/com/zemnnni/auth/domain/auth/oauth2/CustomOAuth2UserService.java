/**
 * @작성자 : jaemin.shin
 * @파일명 : CustomOAuth2UserService
 * @작성일 : 2026-06-26
 * @설명 : OAuth2 인증 완료 후 통합계정 연동 여부 판별 + pending 토큰 생성
 *         - 연동된 계정 있음  → status=existing, pending 토큰 반환 (바로 로그인 안 함)
 *         - 연동된 계정 없음  → status=new,      pending 토큰 반환 (가입 안내)
 */
package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.security.oauth2.client.userinfo.DefaultOAuth2UserService;
import org.springframework.security.oauth2.client.userinfo.OAuth2UserRequest;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;
import org.springframework.security.oauth2.core.user.DefaultOAuth2User;
import org.springframework.security.oauth2.core.user.OAuth2User;
import org.springframework.stereotype.Service;

import java.util.Collections;
import java.util.Map;

@Slf4j
@Service
public class CustomOAuth2UserService extends DefaultOAuth2UserService {

    private final UserRepository          userRepository;
    private final UserOauthRepository     userOauthRepository;
    private final OAuthPendingStore pendingStore;

    public CustomOAuth2UserService(UserRepository userRepository,
                                   UserOauthRepository userOauthRepository,
                                   OAuthPendingStore pendingStore) {
        this.userRepository      = userRepository;
        this.userOauthRepository = userOauthRepository;
        this.pendingStore        = pendingStore;
    }

    @Override
    public OAuth2User loadUser(OAuth2UserRequest userRequest) throws OAuth2AuthenticationException {
        OAuth2User oAuth2User = super.loadUser(userRequest);
        String provider = userRequest.getClientRegistration().getRegistrationId().toUpperCase();

        OAuthUserInfo info = extractUserInfo(provider, oAuth2User.getAttributes());
        log.debug("[CustomOAuth2UserService] OAuth 사용자 정보 추출 - provider: {}, uid: {}", provider, info.providerUid());

        String pendingToken = resolvePending(provider, info);

        return new DefaultOAuth2User(
                Collections.emptyList(),
                Map.of("pendingToken", pendingToken),
                "pendingToken"
        );
    }

    private String resolvePending(String provider, OAuthUserInfo info) {
        /* 1. user_oauth 테이블에서 (provider, providerUid) 조회 */
        return userOauthRepository.findByProviderAndProviderUid(provider, info.providerUid())
                .map(oauth -> {
                    /* 연동된 통합계정 존재 → existing */
                    log.info("[CustomOAuth2UserService] 기존 연동 계정 확인 - userId: {}, provider: {}", oauth.getUserId(), provider);
                    return pendingStore.save(
                            pendingStore.buildExisting(oauth.getUserId(), provider, info.providerUid(), info.email(), info.nickname())
                    );
                })
                .orElseGet(() -> {
                    /* 2. email 로 통합계정 검색 (다른 경로로 가입한 경우) */
                    if (info.email() != null && !info.email().isBlank()) {
                        return userRepository.findByEmail(info.email())
                                .map(user -> {
                                    log.info("[CustomOAuth2UserService] 이메일 일치 계정 확인 - userId: {}, provider: {}", user.getId(), provider);
                                    return pendingStore.save(
                                            pendingStore.buildExisting(user.getId(), provider, info.providerUid(), info.email(), info.nickname())
                                    );
                                })
                                .orElseGet(() -> newPending(provider, info));
                    }
                    return newPending(provider, info);
                });
    }

    private String newPending(String provider, OAuthUserInfo info) {
        log.info("[CustomOAuth2UserService] 신규 가입 안내 - provider: {}, email: {}", provider, info.email());
        return pendingStore.save(pendingStore.buildNew(provider, info.providerUid(), info.email(), info.nickname()));
    }

    @SuppressWarnings("unchecked")
    private OAuthUserInfo extractUserInfo(String provider, Map<String, Object> attrs) {
        return switch (provider.toLowerCase()) {
            case "google" -> new OAuthUserInfo(
                    String.valueOf(attrs.get("sub")),
                    String.valueOf(attrs.getOrDefault("email", "")),
                    String.valueOf(attrs.getOrDefault("name", ""))
            );
            case "kakao" -> {
                Map<String, Object> account = (Map<String, Object>) attrs.getOrDefault("kakao_account", Map.of());
                Map<String, Object> profile = (Map<String, Object>) account.getOrDefault("profile", Map.of());
                yield new OAuthUserInfo(
                        String.valueOf(attrs.get("id")),
                        String.valueOf(account.getOrDefault("email", "")),
                        String.valueOf(profile.getOrDefault("nickname", ""))
                );
            }
            default -> throw new OAuth2AuthenticationException("지원하지 않는 OAuth2 provider: " + provider);
        };
    }

    record OAuthUserInfo(String providerUid, String email, String nickname) {}
}
