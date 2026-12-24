/**
 * @작성자 : jaemin.shin
 * @파일명 : CustomOAuth2UserService
 * @작성일 : 2026-06-26
 * @설명 : OAuth2 인증 완료 후 통합계정 연동 여부 판별 + pending 토큰 생성
 *         - 이 소셜 계정이 이어진 계정 있음       → status=existing (바로 로그인 안 함)
 *         - 없고, 같은 이메일의 통합계정이 있음   → 양쪽 다 확인된 이메일이면 status=link (확인 화면을 거쳐 잇는다),
 *                                                   아니면 status=email_in_use (잇지 않는다)
 *         - 둘 다 없음                           → status=new (가입 안내)
 */
package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserOauth;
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
import java.util.List;
import java.util.Map;
import java.util.Optional;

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

        String pendingToken = createPending(provider, oAuth2User.getAttributes());

        return new DefaultOAuth2User(
                Collections.emptyList(),
                Map.of("pendingToken", pendingToken),
                "pendingToken"
        );
    }

    /* 소셜 쪽이 준 정보로 대기 정보를 만든다. 로그에는 내부 ID와 provider만 남긴다(이메일·토큰·소셜 사용자 id는 남기지 않는다) */
    String createPending(String provider, Map<String, Object> attrs) {
        OAuthUserInfo info = extractUserInfo(provider, attrs);
        if (info.providerUid().isBlank()) {
            throw new OAuth2AuthenticationException("OAuth2 사용자 id가 없습니다.");
        }

        /* 1. 이 소셜 계정(provider + provider의 사용자 id)이 이미 통합계정에 이어져 있으면 그 계정으로 로그인 확인 */
        Optional<UserOauth> linked = userOauthRepository.findByProviderAndProviderUid(provider, info.providerUid());
        if (linked.isPresent()) {
            log.info("[CustomOAuth2UserService] 기존 연동 계정 확인 - userId: {}, provider: {}", linked.get().getUserId(), provider);
            return pendingStore.save(pendingStore.buildExisting(linked.get().getUserId(), provider, info.providerUid(),
                    info.email(), info.emailVerified(), info.nickname()));
        }

        /* 2. 이어져 있지 않은데 같은 이메일의 통합계정이 있으면 여기서 잇지 않는다.
              양쪽 다 확인된 이메일일 때만 "잇기 확인" 대기 정보를 남기고(사용자가 확인 화면에서 눌러야 이어진다),
              아니면 로그인도 가입도 되지 않는 대기 정보만 남긴다 */
        List<User> sameEmail = info.email().isBlank()
                ? List.of()
                : userRepository.findAllByNormalizedEmail(OAuthEmailLink.normalize(info.email()));
        if (!sameEmail.isEmpty()) {
            Optional<User> target = linkTarget(provider, info, sameEmail);
            if (target.isPresent()) {
                log.info("[CustomOAuth2UserService] 같은 이메일의 통합계정에 잇기 확인 대기 - userId: {}, provider: {}", target.get().getId(), provider);
                return pendingStore.save(pendingStore.buildLink(target.get().getId(), provider, info.providerUid(),
                        info.email(), info.nickname()));
            }
            log.info("[CustomOAuth2UserService] 같은 이메일의 통합계정이 있지만 이을 조건이 아니어서 잇지 않음 - provider: {}", provider);
            return pendingStore.save(pendingStore.buildEmailInUse(provider, info.providerUid(),
                    info.email(), info.emailVerified(), info.nickname()));
        }

        log.info("[CustomOAuth2UserService] 신규 가입 안내 - provider: {}, emailVerified: {}", provider, info.emailVerified());
        return pendingStore.save(pendingStore.buildNew(provider, info.providerUid(),
                info.email(), info.emailVerified(), info.nickname()));
    }

    /* 이을 수 있는 계정을 고른다. 모두 참이어야 한다:
       지금 소셜 쪽이 이메일을 확인했다고 알려 줌, 같은 이메일의 계정이 하나뿐임, 그 계정이 쓰는 계정이고 이메일이 확인된 소셜 이메일로 저장됨,
       그 계정에 같은 provider의 다른 소셜 계정이 이어져 있지 않음 */
    private Optional<User> linkTarget(String provider, OAuthUserInfo info, List<User> sameEmail) {
        if (!info.emailVerified() || sameEmail.size() != 1) {
            return Optional.empty();
        }
        User user = sameEmail.get(0);
        if (!OAuthEmailLink.accountAllowsLink(user) || userOauthRepository.existsByUserIdAndProvider(user.getId(), provider)) {
            return Optional.empty();
        }
        return Optional.of(user);
    }

    @SuppressWarnings("unchecked")
    private OAuthUserInfo extractUserInfo(String provider, Map<String, Object> attrs) {
        return switch (provider.toLowerCase()) {
            case "google" -> new OAuthUserInfo(
                    text(attrs.get("sub")),
                    text(attrs.get("email")),
                    isTrue(attrs.get("email_verified")),
                    text(attrs.get("name"))
            );
            case "kakao" -> {
                Map<String, Object> account = attrs.get("kakao_account") instanceof Map<?, ?> m ? (Map<String, Object>) m : Map.of();
                Map<String, Object> profile = account.get("profile") instanceof Map<?, ?> m ? (Map<String, Object>) m : Map.of();
                yield new OAuthUserInfo(
                        text(attrs.get("id")),
                        text(account.get("email")),
                        isTrue(account.get("is_email_valid")) && isTrue(account.get("is_email_verified")),
                        text(profile.get("nickname"))
                );
            }
            default -> throw new OAuth2AuthenticationException("지원하지 않는 OAuth2 provider: " + provider);
        };
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value).trim();
    }

    private static boolean isTrue(Object value) {
        return Boolean.TRUE.equals(value) || "true".equalsIgnoreCase(text(value));
    }

    record OAuthUserInfo(String providerUid, String email, boolean emailVerified, String nickname) {}
}
