package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.dto.OAuthPendingResponse;
import com.zemnnni.auth.domain.auth.dto.OAuthRegisterRequest;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore;
import com.zemnnni.auth.domain.auth.oauth2.OAuthPendingStore.PendingEntry;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.JwtUtils;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthPendingServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 컨트롤러에서 옮긴 소셜 로그인 확인·가입 로직 — 대기 정보 표시, 기존 계정 연결 로그인, 신규 가입 검증·토큰 발급 (A-5d)
 */
@ExtendWith(MockitoExtension.class)
class OAuthPendingServiceTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private OAuthPendingStore pendingStore;
    @Mock private UserRepository userRepository;
    @Mock private UserOauthRepository userOauthRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private RefreshTokenService refreshTokenService;
    @Mock private UserRoleResolver userRoleResolver;

    @InjectMocks
    private OAuthPendingService service;

    private static PendingEntry entry(final String status, final String userId) {
        return new PendingEntry(status, userId, "KAKAO", "kakao-1", "hong@example.com", "홍길동", LocalDateTime.now().plusMinutes(5));
    }

    @Test
    @DisplayName("대기 정보는 이메일을 가려서 보여 준다")
    void pendingShowsMaskedEmail() {
        given(pendingStore.get("t1")).willReturn(entry("new", null));

        OAuthPendingResponse response = service.getPending("t1");

        assertThat(response.status()).isEqualTo("new");
        assertThat(response.email()).isEqualTo("h***@example.com");
        assertThat(response.nickname()).isEqualTo("홍길동");
    }

    @Test
    @DisplayName("만료·없는 대기 토큰은 OAUTH_SESSION_EXPIRED")
    void expiredPending() {
        given(pendingStore.get("gone")).willReturn(null);

        assertThatThrownBy(() -> service.getPending("gone"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_SESSION_EXPIRED);
    }

    @Test
    @DisplayName("기존 계정 확인: 연동이 없으면 추가하고, 대기 정보를 지우고, 액세스·리프레시 토큰을 발급한다")
    void confirmExistingAccount() {
        /* given */
        given(pendingStore.get("t1")).willReturn(entry("existing", USER_ID));
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).nickname("홍길동").useYn("Y").build()));
        given(userOauthRepository.existsByUserIdAndProvider(USER_ID, "KAKAO")).willReturn(false);
        given(userRoleResolver.resolvePrimaryRole(USER_ID)).willReturn("USER");
        given(refreshTokenService.issue(USER_ID)).willReturn("refresh-raw");

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.confirm("t1");

        /* then */
        verify(userOauthRepository).save(any());
        verify(pendingStore).remove("t1");
        assertThat(result.refreshToken()).isEqualTo("refresh-raw");
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).getSubject()).isEqualTo(USER_ID);
        assertThat(result.body().getUser().getId()).isEqualTo(USER_ID);
    }

    @Test
    @DisplayName("비활성 계정은 확인 로그인을 거부한다(ACCOUNT_DISABLED)")
    void confirmRejectsDisabledAccount() {
        given(pendingStore.get("t1")).willReturn(entry("existing", USER_ID));
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(User.builder().id(USER_ID).useYn("N").build()));

        assertThatThrownBy(() -> service.confirm("t1"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.ACCOUNT_DISABLED);
        verify(pendingStore, never()).remove(any());
    }

    @Test
    @DisplayName("신규 가입: 닉네임이 비면 NICKNAME_REQUIRED, 이미 연결된 계정이면 OAUTH_ALREADY_LINKED")
    void registerValidation() {
        OAuthRegisterRequest blank = new OAuthRegisterRequest();
        blank.setToken("t1");
        blank.setNickname("  ");
        assertThatThrownBy(() -> service.register(blank))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.NICKNAME_REQUIRED);

        OAuthRegisterRequest request = new OAuthRegisterRequest();
        request.setToken("t1");
        request.setNickname("홍길동");
        given(pendingStore.get("t1")).willReturn(entry("existing", USER_ID));
        assertThatThrownBy(() -> service.register(request))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.OAUTH_ALREADY_LINKED);
    }

    @Test
    @DisplayName("신규 가입: 계정·연동·기본 역할을 만들고 USER 역할 토큰을 발급한다")
    void registerCreatesAccount() {
        /* given */
        OAuthRegisterRequest request = new OAuthRegisterRequest();
        request.setToken("t1");
        request.setNickname(" 새사용자 ");
        given(pendingStore.get("t1")).willReturn(entry("new", null));
        given(roleRepository.findByRoleName(any())).willReturn(Optional.of(Role.builder().id("role-user").roleName("ROLE_USER").build()));
        given(refreshTokenService.issue(any())).willReturn("refresh-raw");

        /* when */
        OAuthPendingService.OAuthLoginResult result = service.register(request);

        /* then */
        verify(userRepository).save(any(User.class));
        verify(userOauthRepository).save(any());
        verify(userRoleRepository).save(any());
        verify(pendingStore).remove("t1");
        assertThat(result.body().getUser().getNickname()).isEqualTo("새사용자");
        assertThat(JwtUtils.parseAndValidateToken(result.accessToken()).get("role", String.class)).isEqualTo("USER");
    }
}
