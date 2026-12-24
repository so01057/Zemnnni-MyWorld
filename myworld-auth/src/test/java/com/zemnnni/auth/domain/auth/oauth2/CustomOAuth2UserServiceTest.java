package com.zemnnni.auth.domain.auth.oauth2;

import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.entity.UserOauth;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;

import java.util.HashMap;
import java.util.Map;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : CustomOAuth2UserServiceTest
 * @작성일 : 2026-12-24
 * @설명 : 소셜 쪽 정보로 대기 정보를 만드는 규칙 — 이어진 소셜 계정만 existing, 같은 이메일의 계정은 잇지 않음, 이메일 확인 여부 읽기 (T-66a)
 */
@ExtendWith(MockitoExtension.class)
class CustomOAuth2UserServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final String EMAIL = "hong@example.com";

    @Mock private UserRepository userRepository;
    @Mock private UserOauthRepository userOauthRepository;

    private OAuthPendingStore store;
    private CustomOAuth2UserService service;

    @BeforeEach
    void setUp() {
        store = new OAuthPendingStore();
        service = new CustomOAuth2UserService(userRepository, userOauthRepository, store);
    }

    private PendingEntry pendingOf(final String provider, final Map<String, Object> attrs) {
        String token = service.createPending(provider, attrs);
        return store.get(token, store.bindBrowser(token));
    }

    private static Map<String, Object> google(final String sub, final String email, final Object emailVerified) {
        Map<String, Object> attrs = new HashMap<>();
        attrs.put("sub", sub);
        attrs.put("email", email);
        attrs.put("email_verified", emailVerified);
        attrs.put("name", "홍길동");
        return attrs;
    }

    private static Map<String, Object> kakao(final Object id, final String email, final Object valid, final Object verified) {
        Map<String, Object> account = new HashMap<>();
        account.put("email", email);
        account.put("is_email_valid", valid);
        account.put("is_email_verified", verified);
        account.put("profile", Map.of("nickname", "홍길동"));
        Map<String, Object> attrs = new HashMap<>();
        attrs.put("id", id);
        attrs.put("kakao_account", account);
        return attrs;
    }

    @Test
    @DisplayName("이 소셜 계정이 이미 이어져 있으면 그 통합계정의 existing이다(이메일은 보지 않는다)")
    void linkedAccountIsExisting() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-1"))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("GOOGLE").providerUid("g-1").build()));

        PendingEntry entry = pendingOf("GOOGLE", google("g-1", EMAIL, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EXISTING);
        assertThat(entry.userId()).isEqualTo(USER_ID);
        verify(userRepository, never()).findByEmail(any());
    }

    @Test
    @DisplayName("이어져 있지 않은데 같은 이메일의 통합계정이 있으면, 이메일이 확인됐어도 그 계정을 가리키지 않는다")
    void sameEmailVerifiedIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-2")).willReturn(Optional.empty());
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.of(User.builder().id(USER_ID).email(EMAIL).build()));

        PendingEntry entry = pendingOf("GOOGLE", google("g-2", EMAIL, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
        assertThat(entry.userId()).isNull();
        assertThat(entry.emailVerified()).isTrue();
    }

    @Test
    @DisplayName("확인되지 않은 이메일이 기존 계정과 같아도 그 계정을 가리키지 않는다")
    void sameEmailUnverifiedIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "77")).willReturn(Optional.empty());
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.of(User.builder().id(USER_ID).email(EMAIL).build()));

        PendingEntry entry = pendingOf("KAKAO", kakao(77L, EMAIL, true, false));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
        assertThat(entry.userId()).isNull();
        assertThat(entry.emailVerified()).isFalse();
    }

    @Test
    @DisplayName("구글: email_verified가 참일 때만 확인된 이메일이다")
    void googleEmailVerified() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.empty());

        assertThat(pendingOf("GOOGLE", google("g-1", EMAIL, true)).emailVerified()).isTrue();
        assertThat(pendingOf("GOOGLE", google("g-1", EMAIL, "true")).emailVerified()).isTrue();
        assertThat(pendingOf("GOOGLE", google("g-1", EMAIL, false)).emailVerified()).isFalse();
        assertThat(pendingOf("GOOGLE", google("g-1", EMAIL, null)).emailVerified()).isFalse();
        assertThat(pendingOf("GOOGLE", google("g-1", EMAIL, "yes")).emailVerified()).isFalse();
    }

    @Test
    @DisplayName("카카오: is_email_valid와 is_email_verified가 모두 참일 때만 확인된 이메일이다")
    void kakaoEmailVerified() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findByEmail(EMAIL)).willReturn(Optional.empty());

        PendingEntry both = pendingOf("KAKAO", kakao(77L, EMAIL, true, true));
        assertThat(both.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
        assertThat(both.providerUid()).isEqualTo("77");
        assertThat(both.nickname()).isEqualTo("홍길동");
        assertThat(both.emailVerified()).isTrue();

        assertThat(pendingOf("KAKAO", kakao(77L, EMAIL, true, false)).emailVerified()).isFalse();
        assertThat(pendingOf("KAKAO", kakao(77L, EMAIL, false, true)).emailVerified()).isFalse();
        assertThat(pendingOf("KAKAO", kakao(77L, EMAIL, null, null)).emailVerified()).isFalse();
    }

    @Test
    @DisplayName("이메일이 없으면 이메일로 계정을 찾지 않고 new다. 빠진 값이 \"null\" 글자로 들어가지 않는다")
    void missingEmail() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "77")).willReturn(Optional.empty());

        PendingEntry entry = pendingOf("KAKAO", Map.of("id", 77L));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
        assertThat(entry.email()).isEmpty();
        assertThat(entry.nickname()).isEmpty();
        assertThat(entry.emailVerified()).isFalse();
        verify(userRepository, never()).findByEmail(any());
    }

    @Test
    @DisplayName("소셜 사용자 id가 없으면 대기 정보를 만들지 않는다")
    void missingProviderUid() {
        assertThatThrownBy(() -> service.createPending("GOOGLE", google(null, EMAIL, true)))
                .isInstanceOf(OAuth2AuthenticationException.class);
        verify(userOauthRepository, never()).findByProviderAndProviderUid(any(), any());
    }
}
