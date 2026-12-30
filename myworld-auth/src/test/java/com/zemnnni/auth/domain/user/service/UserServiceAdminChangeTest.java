package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : UserServiceAdminChangeTest
 * @작성일 : 2026-12-28
 * @설명 : 역할과 사용 여부를 바꿀 때 거절하는 것과 로그아웃 시각을 적는 순서(T-142). 겹치는 요청은 AdminChangePostgresTest가 본다.
 */
@ExtendWith(MockitoExtension.class)
class UserServiceAdminChangeTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final String ADMIN_ID = "01hqp15admin00000000000000";

    @Mock private UserRepository userRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserPreferenceRepository userPreferenceRepository;
    @Mock private PasswordEncoder passwordEncoder;
    @Mock private UserRoleResolver userRoleResolver;
    @Mock private UserRowLock userRowLock;
    @Mock private LastAdminGuard lastAdminGuard;
    @Mock private LogoutTimeRecorder logoutTimeRecorder;
    @Mock private ApiKeyService apiKeyService;

    private UserService service;

    @BeforeEach
    void setUp() {
        service = new UserService(userRepository, roleRepository, userRoleRepository, userPreferenceRepository,
                passwordEncoder, userRoleResolver, userRowLock, lastAdminGuard, logoutTimeRecorder, apiKeyService);
    }

    private User locked(final String id, final String useYn) {
        User user = User.builder().id(id).loginId("t142").nickname("t142").status("ACTIVE").useYn(useYn).build();
        given(userRowLock.lockActiveUser(id)).willReturn(Optional.of(user));
        return user;
    }

    private void role(final String name) {
        given(roleRepository.findByRoleName("ROLE_" + name))
                .willReturn(Optional.of(Role.builder().id("role-" + name).roleName("ROLE_" + name).build()));
    }

    private static void assertRejected(final Runnable change, final AuthErrorCode expected) {
        assertThatThrownBy(change::run).isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    @Test
    @DisplayName("역할을 낮추면 남은 관리자를 확인하고, 바꾼 것을 DB에 보낸 뒤 로그아웃 시각을 적는다")
    void demotionMarksAfterFlush() {
        User user = locked(USER_ID, "Y");
        role("USER");
        given(userRoleResolver.resolvePrimaryRole(USER_ID)).willReturn("ADMIN");

        service.changeRole(USER_ID, "USER", ADMIN_ID);

        InOrder order = inOrder(userRowLock, lastAdminGuard, userRoleRepository, userRepository, logoutTimeRecorder);
        order.verify(userRowLock).lockActiveUser(USER_ID);
        order.verify(lastAdminGuard).requireAnotherAdmin(eq(user), anyLong());
        order.verify(userRoleRepository).save(any());
        order.verify(userRepository).flush();
        order.verify(logoutTimeRecorder).recordAndWaitForNextSecond(USER_ID);
    }

    @Test
    @DisplayName("역할을 올리거나 그대로 두면 로그아웃 시각을 적지 않는다")
    void noMarkWithoutDemotion() {
        locked(USER_ID, "Y");
        role("ADMIN");
        given(userRoleResolver.resolvePrimaryRole(USER_ID)).willReturn("USER", "ADMIN");

        service.changeRole(USER_ID, "ADMIN", ADMIN_ID);
        service.changeRole(USER_ID, "ADMIN", ADMIN_ID);

        verifyNoInteractions(lastAdminGuard, logoutTimeRecorder);
    }

    @Test
    @DisplayName("자기 계정은 역할을 낮추거나 끌 수 없고, 이미 가진 ADMIN을 다시 고르는 것은 된다")
    void ownAccount() {
        locked(ADMIN_ID, "Y");
        role("USER");
        role("ADMIN");
        given(userRoleResolver.resolvePrimaryRole(ADMIN_ID)).willReturn("ADMIN");

        assertRejected(() -> service.changeRole(ADMIN_ID, "USER", ADMIN_ID), AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);
        assertRejected(() -> service.toggleStatus(ADMIN_ID, ADMIN_ID), AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED);
        verify(userRoleRepository, never()).save(any());

        assertThat(service.changeRole(ADMIN_ID, "ADMIN", ADMIN_ID).getRole()).isEqualTo("ADMIN");
        verifyNoInteractions(logoutTimeRecorder);
    }

    @Test
    @DisplayName("계정을 끄면 로그아웃 시각을 적고, 켜면 적지 않는다")
    void marksOnlyWhenDisabled() {
        User user = locked(USER_ID, "N");

        service.toggleStatus(USER_ID, ADMIN_ID);
        assertThat(user.getUseYn()).isEqualTo("Y");
        verifyNoInteractions(lastAdminGuard, logoutTimeRecorder);

        service.toggleStatus(USER_ID, ADMIN_ID);
        assertThat(user.getUseYn()).isEqualTo("N");
        verify(logoutTimeRecorder).recordAndWaitForNextSecond(USER_ID);
    }

    @Test
    @DisplayName("마지막 관리자는 끌 수 없고 값도 그대로다")
    void lastAdminCannotBeDisabled() {
        User user = locked(USER_ID, "Y");
        willThrow(new ZemnnniException(AuthErrorCode.LAST_ADMIN_REQUIRED)).given(lastAdminGuard).requireAnotherAdmin(eq(user), anyLong());

        assertRejected(() -> service.toggleStatus(USER_ID, ADMIN_ID), AuthErrorCode.LAST_ADMIN_REQUIRED);

        assertThat(user.getUseYn()).isEqualTo("Y");
        verify(userRepository, never()).save(any());
        verifyNoInteractions(logoutTimeRecorder);
    }
}
