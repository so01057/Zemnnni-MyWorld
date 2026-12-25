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
import com.zemnnni.auth.global.validation.InputText;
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
        OAuthUserInfo given = extractUserInfo(provider, attrs);
        OAuthUserInfo info = withoutTooLongEmail(provider, given);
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

        /* 견줄 수 없는 이메일이면 계정을 찾지도, 잇지도, 새로 가입시키지도 않는다. 소셜 쪽이 준 그대로의 값으로 본다 */
        if (!OAuthEmailLink.comparable(given.email())) {
            log.info("[CustomOAuth2UserService] 견줄 수 없는 이메일이어서 잇지 않음 - provider: {}, reason: {}",
                    provider, OAuthEmailLink.Reject.EMAIL_NOT_COMPARABLE);
            return pendingStore.save(pendingStore.buildEmailInUse(provider, info.providerUid(),
                    info.email(), info.emailVerified(), info.nickname()));
        }

        /* 2. 이어져 있지 않은데 같은 이메일의 통합계정이 있으면 여기서 잇지 않는다.
              양쪽 다 확인된 이메일일 때만 "잇기 확인" 대기 정보를 남기고(사용자가 확인 화면에서 눌러야 이어진다),
              아니면 로그인도 가입도 되지 않는 대기 정보만 남긴다 */
        List<User> sameEmail = info.email().isBlank()
                ? List.of()
                : userRepository.findAllByNormalizedEmail(OAuthEmailLink.normalize(info.email()));
        if (!sameEmail.isEmpty()) {
            OAuthEmailLink.Reject reject = linkRejection(provider, info, sameEmail);
            if (reject == null) {
                User target = sameEmail.get(0);
                log.info("[CustomOAuth2UserService] 같은 이메일의 통합계정에 잇기 확인 대기 - userId: {}, provider: {}", target.getId(), provider);
                return pendingStore.save(pendingStore.buildLink(target.getId(), provider, info.providerUid(),
                        info.email(), info.nickname()));
            }
            /* 같은 이메일의 계정이 여럿이면 어느 하나를 가리킬 수 없어 id 자리에 수를 남긴다 */
            log.info("[CustomOAuth2UserService] 같은 이메일의 통합계정이 있지만 이을 조건이 아니어서 잇지 않음 - userId: {}, provider: {}, reason: {}",
                    sameEmail.size() == 1 ? sameEmail.get(0).getId() : "(" + sameEmail.size() + "개)", provider, reject);
            return pendingStore.save(pendingStore.buildEmailInUse(provider, info.providerUid(),
                    info.email(), info.emailVerified(), info.nickname()));
        }

        log.info("[CustomOAuth2UserService] 신규 가입 안내 - provider: {}, emailVerified: {}", provider, info.emailVerified());
        return pendingStore.save(pendingStore.buildNew(provider, info.providerUid(),
                info.email(), info.emailVerified(), info.nickname()));
    }

    /* 소셜 쪽이 준 이메일이 이메일 칸보다 길면 이메일이 없는 소셜 계정으로 다룬다(확인된 이메일로도 치지 않는다).
       이메일 없이 가입하는 경로를 그대로 타고, 로그에는 이메일 원문을 남기지 않는다 */
    private OAuthUserInfo withoutTooLongEmail(String provider, OAuthUserInfo info) {
        if (!OAuthEmailLink.tooLong(info.email())) {
            return info;
        }
        log.info("[CustomOAuth2UserService] 이메일이 길어 저장하지 않음 - provider: {}", provider);
        return new OAuthUserInfo(info.providerUid(), "", false, info.nickname());
    }

    /* 같은 이메일의 계정에 이을 수 없는 까닭. 이을 수 있으면 null이고 그때 대상은 하나뿐인 그 계정이다. 모두 참이어야 한다:
       지금 소셜 쪽이 이메일을 확인했다고 알려 줌, 같은 이메일의 계정이 하나뿐임, 그 계정이 쓰는 계정이고 이메일이 확인된 소셜 이메일로 저장됨,
       그 계정에 같은 provider의 다른 소셜 계정이 이어져 있지 않음 */
    private OAuthEmailLink.Reject linkRejection(String provider, OAuthUserInfo info, List<User> sameEmail) {
        if (!info.emailVerified()) {
            return OAuthEmailLink.Reject.PROVIDER_EMAIL_UNVERIFIED;
        }
        if (sameEmail.size() != 1) {
            return OAuthEmailLink.Reject.EMAIL_NOT_UNIQUE;
        }
        User user = sameEmail.get(0);
        OAuthEmailLink.Reject account = OAuthEmailLink.accountRejection(user);
        if (account != null) {
            return account;
        }
        return userOauthRepository.existsByUserIdAndProvider(user.getId(), provider)
                ? OAuthEmailLink.Reject.PROVIDER_ALREADY_LINKED : null;
    }

    @SuppressWarnings("unchecked")
    private OAuthUserInfo extractUserInfo(String provider, Map<String, Object> attrs) {
        return switch (provider.toLowerCase()) {
            case "google" -> new OAuthUserInfo(
                    id(attrs.get("sub")),
                    email(attrs.get("email")),
                    isTrue(attrs.get("email_verified")),
                    nickname(attrs.get("name"))
            );
            case "kakao" -> {
                Map<String, Object> account = attrs.get("kakao_account") instanceof Map<?, ?> m ? (Map<String, Object>) m : Map.of();
                Map<String, Object> profile = account.get("profile") instanceof Map<?, ?> m ? (Map<String, Object>) m : Map.of();
                yield new OAuthUserInfo(
                        id(attrs.get("id")),
                        email(account.get("email")),
                        isTrue(account.get("is_email_valid")) && isTrue(account.get("is_email_verified")),
                        nickname(profile.get("nickname"))
                );
            }
            default -> throw new OAuth2AuthenticationException("지원하지 않는 OAuth2 provider: " + provider);
        };
    }

    private static String text(Object value) {
        return value == null ? "" : String.valueOf(value).trim();
    }

    /* 소셜 쪽이 준 사용자 id. 제어 문자가 있으면 id가 없는 것과 같게 다뤄 로그인을 실패로 끝낸다 */
    private static String id(Object value) {
        return value != null && InputText.hasControlCharacter(String.valueOf(value)) ? "" : text(value);
    }

    /* 소셜 쪽이 준 이메일. 제어 문자가 있으면 다듬지 않고 그대로 둬 "견줄 수 없는 이메일"이 되게 한다 */
    private static String email(Object value) {
        return value != null && InputText.hasControlCharacter(String.valueOf(value)) ? String.valueOf(value) : text(value);
    }

    /* 소셜 쪽이 준 닉네임. 제어 문자는 빼고 쓴다 */
    private static String nickname(Object value) {
        return value == null ? "" : InputText.withoutControlCharacters(String.valueOf(value)).trim();
    }

    private static boolean isTrue(Object value) {
        return Boolean.TRUE.equals(value) || "true".equalsIgnoreCase(text(value));
    }

    record OAuthUserInfo(String providerUid, String email, boolean emailVerified, String nickname) {}
}
