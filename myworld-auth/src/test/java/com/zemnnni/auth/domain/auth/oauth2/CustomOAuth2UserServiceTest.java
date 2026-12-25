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
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.security.oauth2.core.OAuth2AuthenticationException;

import java.util.HashMap;
import java.util.List;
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
 * @설명 : 소셜 쪽 정보로 대기 정보를 만드는 규칙 — 이어진 소셜 계정만 existing, 같은 이메일의 계정은 양쪽 다 확인된 이메일일 때만 잇기 대기, 이메일 확인 여부 읽기 (T-66a, T-66b)
 */
@ExtendWith({MockitoExtension.class, OutputCaptureExtension.class})
class CustomOAuth2UserServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final String EMAIL = "hong@example.com";
    private static final String NOT_COMPARABLE_EMAIL = "홍길동@example.com";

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
        verify(userRepository, never()).findAllByNormalizedEmail(any());
    }

    /* 확인된 소셜 이메일로 저장된, 쓰는 계정 */
    private static User.UserBuilder<?, ?> verifiedAccount() {
        return User.builder().id(USER_ID).email(EMAIL).emailVerifiedYn("Y").useYn("Y").status("ACTIVE");
    }

    @Test
    @DisplayName("양쪽 다 확인된 이메일이면 잇기 확인 대기(link)다. 여기서는 연동을 만들지 않는다")
    void bothVerifiedIsLinkPending() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-2")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "GOOGLE")).willReturn(false);

        PendingEntry entry = pendingOf("GOOGLE", google("g-2", EMAIL, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_LINK);
        assertThat(entry.userId()).isEqualTo(USER_ID);
        assertThat(entry.emailVerified()).isTrue();
        verify(userOauthRepository, never()).save(any());
        verify(userOauthRepository, never()).saveAndFlush(any());
    }

    @Test
    @DisplayName("계정 쪽 표식이 없으면(옛 계정, 아이디·비밀번호 계정) 이메일이 확인됐어도 그 계정을 가리키지 않는다")
    void accountWithoutMarkIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-2")).willReturn(Optional.empty());
        User old = verifiedAccount().emailVerifiedYn("N").build();
        User local = verifiedAccount().emailVerifiedYn("N").loginId("hong").password("{noop}x").build();
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(old)).willReturn(List.of(local));

        for (int i = 0; i < 2; i++) {
            PendingEntry entry = pendingOf("GOOGLE", google("g-2", EMAIL, true));

            assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
            assertThat(entry.userId()).isNull();
            assertThat(entry.emailVerified()).isTrue();
        }
    }

    @Test
    @DisplayName("지금 소셜 쪽이 확인하지 않은 이메일이면, 계정 쪽이 확인된 이메일이어도 그 계정을 가리키지 않는다")
    void sameEmailUnverifiedIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "77")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));

        PendingEntry entry = pendingOf("KAKAO", kakao(77L, EMAIL, true, false));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
        assertThat(entry.userId()).isNull();
        assertThat(entry.emailVerified()).isFalse();
    }

    @Test
    @DisplayName("그 계정에 같은 provider의 다른 소셜 계정이 이미 이어져 있으면 잇기 대기를 만들지 않는다")
    void sameProviderAlreadyLinkedIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("KAKAO", "78")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "KAKAO")).willReturn(true);

        PendingEntry entry = pendingOf("KAKAO", kakao(78L, EMAIL, true, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
        assertThat(entry.userId()).isNull();
    }

    @Test
    @DisplayName("정지된 계정, 탈퇴한 계정, 같은 이메일로 보이는 계정이 둘 이상이면 잇기 대기를 만들지 않는다")
    void unusableOrAmbiguousAccountIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-2")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL))
                .willReturn(List.of(verifiedAccount().useYn("N").build()))
                .willReturn(List.of(verifiedAccount().status("DELETED").build()))
                .willReturn(List.of(verifiedAccount().build(), verifiedAccount().id("01hqp15other0000000000000").email("Hong@example.com").build()));

        for (int i = 0; i < 3; i++) {
            PendingEntry entry = pendingOf("GOOGLE", google("g-2", EMAIL, true));

            assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
            assertThat(entry.userId()).isNull();
        }
        verify(userOauthRepository, never()).existsByUserIdAndProvider(any(), any());
    }

    @Test
    @DisplayName("이메일은 앞뒤 공백을 떼고 소문자로 맞춰 찾는다. 대소문자만 다른 이메일은 같은 이메일이고, 점·더하기 변형은 다른 이메일이다")
    void emailIsComparedTrimmedAndLowercased() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().build()));

        PendingEntry upper = pendingOf("GOOGLE", google("g-2", "  Hong@Example.COM ", true));
        PendingEntry dotted = pendingOf("GOOGLE", google("g-3", "ho.ng@example.com", true));
        PendingEntry plus = pendingOf("GOOGLE", google("g-4", "hong+a@example.com", true));

        assertThat(upper.status()).isEqualTo(OAuthPendingStore.STATUS_LINK);
        assertThat(upper.userId()).isEqualTo(USER_ID);
        assertThat(dotted.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
        assertThat(plus.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
        verify(userRepository).findAllByNormalizedEmail("ho.ng@example.com");
        verify(userRepository).findAllByNormalizedEmail("hong+a@example.com");
    }

    @Test
    @DisplayName("소셜 쪽 이메일이 견줄 수 없는 이메일이면 확인된 이메일이어도 email_in_use다. 계정을 찾지 않고 로그에 이메일이 없다")
    void notComparableSocialEmailIsNotLinked(final CapturedOutput output) {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());

        for (String email : List.of(NOT_COMPARABLE_EMAIL, " " + NOT_COMPARABLE_EMAIL + " ", "가".repeat(100) + "@example.com")) {
            for (boolean verified : new boolean[] {true, false}) {
                PendingEntry entry = pendingOf("GOOGLE", google("g-2", email, verified));

                assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
                assertThat(entry.userId()).isNull();
            }
        }
        verify(userRepository, never()).findAllByNormalizedEmail(any());
        assertThat(output.getAll())
                .contains("견줄 수 없는 이메일이어서 잇지 않음 - provider: GOOGLE, reason: EMAIL_NOT_COMPARABLE")
                .doesNotContain(NOT_COMPARABLE_EMAIL);
    }

    @Test
    @DisplayName("찾은 계정에 저장된 이메일이 견줄 수 없는 이메일이면 email_in_use다")
    void notComparableAccountEmailIsNotLinked() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-2")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of(verifiedAccount().email(NOT_COMPARABLE_EMAIL).build()));

        PendingEntry entry = pendingOf("GOOGLE", google("g-2", EMAIL, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
        assertThat(entry.userId()).isNull();
    }

    @Test
    @DisplayName("이미 이어진 소셜 계정은 이메일이 견줄 수 없어도 existing이다")
    void linkedAccountIsExistingEvenIfEmailIsNotComparable() {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-1"))
                .willReturn(Optional.of(UserOauth.builder().userId(USER_ID).provider("GOOGLE").providerUid("g-1").build()));

        PendingEntry entry = pendingOf("GOOGLE", google("g-1", NOT_COMPARABLE_EMAIL, true));

        assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_EXISTING);
        assertThat(entry.userId()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("구글: email_verified가 참일 때만 확인된 이메일이다")
    void googleEmailVerified() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());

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
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());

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
        verify(userRepository, never()).findAllByNormalizedEmail(any());
    }

    @Test
    @DisplayName("이메일 칸(100자)보다 긴 이메일은 이메일이 없는 소셜 계정으로 다룬다: new, 이메일 비움, 확인 표시 없음. 로그에 이메일 원문이 없다")
    void tooLongEmailIsTreatedAsMissing(final CapturedOutput output) {
        String domain = "@example.com";
        String fits = "a".repeat(100 - domain.length()) + domain;
        String tooLong = "A".repeat(101 - domain.length()) + domain;
        assertThat(fits).hasSize(100);
        assertThat(tooLong).hasSize(101);
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(fits)).willReturn(List.of());

        PendingEntry longOne = pendingOf("GOOGLE", google("g-1", tooLong, true));
        PendingEntry fitting = pendingOf("GOOGLE", google("g-2", fits, true));

        assertThat(longOne.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
        assertThat(longOne.email()).isEmpty();
        assertThat(longOne.emailVerified()).isFalse();
        assertThat(longOne.nickname()).isEqualTo("홍길동");
        assertThat(fitting.email()).isEqualTo(fits);
        assertThat(fitting.emailVerified()).isTrue();
        verify(userRepository, never()).findAllByNormalizedEmail(tooLong.toLowerCase(java.util.Locale.ROOT));
        assertThat(output.getAll())
                .contains("[CustomOAuth2UserService] 이메일이 길어 저장하지 않음 - provider: GOOGLE")
                .doesNotContainIgnoringCase(tooLong);
    }

    @Test
    @DisplayName("잇지 않을 때 로그에 대상 계정의 내부 id와 까닭 코드가 남는다. 계정이 여럿이면 id 대신 수가 남고, 이메일·소셜 사용자 id는 없다")
    void notLinkingLogsAccountIdAndReason(final CapturedOutput output) {
        given(userOauthRepository.findByProviderAndProviderUid("GOOGLE", "g-uid-not-in-log")).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL))
                .willReturn(List.of(verifiedAccount().build()))
                .willReturn(List.of(verifiedAccount().emailVerifiedYn("N").build()))
                .willReturn(List.of(verifiedAccount().useYn("N").build()))
                .willReturn(List.of(verifiedAccount().build(), verifiedAccount().id("01hqp15other00000000000000").build()))
                .willReturn(List.of(verifiedAccount().build()));
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "GOOGLE")).willReturn(true);

        pendingOf("GOOGLE", google("g-uid-not-in-log", EMAIL, false));
        for (int i = 0; i < 4; i++) {
            pendingOf("GOOGLE", google("g-uid-not-in-log", EMAIL, true));
        }

        String one = "이을 조건이 아니어서 잇지 않음 - userId: " + USER_ID + ", provider: GOOGLE, reason: ";
        assertThat(output.getAll())
                .contains(one + "PROVIDER_EMAIL_UNVERIFIED", one + "ACCOUNT_EMAIL_UNVERIFIED", one + "ACCOUNT_DISABLED",
                        one + "PROVIDER_ALREADY_LINKED",
                        "이을 조건이 아니어서 잇지 않음 - userId: (2개), provider: GOOGLE, reason: EMAIL_NOT_UNIQUE")
                .doesNotContainIgnoringCase(EMAIL)
                .doesNotContain("g-uid-not-in-log");
    }

    @Test
    @DisplayName("소셜 사용자 id가 없으면 대기 정보를 만들지 않는다")
    void missingProviderUid() {
        assertThatThrownBy(() -> service.createPending("GOOGLE", google(null, EMAIL, true)))
                .isInstanceOf(OAuth2AuthenticationException.class);
        verify(userOauthRepository, never()).findByProviderAndProviderUid(any(), any());
    }

    @Test
    @DisplayName("소셜이 준 이메일의 글자를 검사함: 제어 문자가 있으면 조회하지 않고 잇지도 가입하지도 않는다")
    void emailCharactersAreChecked() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());

        for (char c : new char[] {0x00, 0x01, 0x0A, 0x1F, 0x7F, 0x85}) {
            for (String email : new String[] {c + EMAIL, EMAIL + c, "ho" + c + "ng@example.com"}) {
                assertThat(pendingOf("GOOGLE", google("g-1", email, true)).status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
                assertThat(pendingOf("KAKAO", kakao(7L, email, true, true)).status()).isEqualTo(OAuthPendingStore.STATUS_EMAIL_IN_USE);
            }
        }
        verify(userRepository, never()).findAllByNormalizedEmail(any());
    }

    @Test
    @DisplayName("소셜이 준 닉네임의 글자를 검사함: 제어 문자는 빼고 쓰고, 남는 것이 없으면 닉네임이 없을 때와 같다")
    void nicknameCharactersAreChecked() {
        given(userOauthRepository.findByProviderAndProviderUid(any(), any())).willReturn(Optional.empty());
        given(userRepository.findAllByNormalizedEmail(EMAIL)).willReturn(List.of());
        String nul = String.valueOf((char) 0);
        Map<String, String> expected = Map.of("홍" + nul + "길동", "홍길동", nul + " 홍길동 " + nul, "홍길동", nul + nul, "", "홍 길동", "홍 길동");

        expected.forEach((given, used) -> {
            Map<String, Object> attrs = google("g-1", EMAIL, true);
            attrs.put("name", given);
            PendingEntry entry = pendingOf("GOOGLE", attrs);
            assertThat(entry.status()).isEqualTo(OAuthPendingStore.STATUS_NEW);
            assertThat(entry.nickname()).isEqualTo(used);
        });
    }

    @Test
    @DisplayName("소셜이 준 사용자 id의 글자를 검사함: 제어 문자가 있으면 조회하지 않고 로그인 실패로 끝낸다")
    void providerUidCharactersAreChecked() {
        for (String uid : new String[] {(char) 0 + "g-1", "g" + (char) 0 + "1"}) {
            assertThatThrownBy(() -> service.createPending("GOOGLE", google(uid, EMAIL, true)))
                    .isInstanceOf(OAuth2AuthenticationException.class);
        }
        verify(userOauthRepository, never()).findByProviderAndProviderUid(any(), any());
    }
}
