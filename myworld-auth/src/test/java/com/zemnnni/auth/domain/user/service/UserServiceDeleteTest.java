package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.repository.UserOauthRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InOrder;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.time.LocalDateTime;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : UserServiceDeleteTest
 * @작성일 : 2026-12-02
 * @설명 : 회원 삭제 시 소셜 연동·리프레시 토큰·개인 설정을 지우고 아이콘을 정리 대상으로 돌리는지 검증 (DM-1)
 */
@ExtendWith(MockitoExtension.class)
class UserServiceDeleteTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private UserRepository userRepository;
    @Mock private RoleRepository roleRepository;
    @Mock private UserRoleRepository userRoleRepository;
    @Mock private UserPreferenceRepository userPreferenceRepository;
    @Mock private PasswordEncoder passwordEncoder;
    @Mock private UserRoleResolver userRoleResolver;
    @Mock private UserOauthRepository userOauthRepository;
    @Mock private RefreshTokenRepository refreshTokenRepository;
    @Mock private UserAppIconRepository userAppIconRepository;

    private UserService service;

    @BeforeEach
    void setUp() {
        service = new UserService(userRepository, roleRepository, userRoleRepository, userPreferenceRepository,
                passwordEncoder, userRoleResolver, userOauthRepository, refreshTokenRepository, userAppIconRepository);
    }

    @Test
    @DisplayName("회원에 딸린 소셜 연동·토큰·설정을 지우고 아이콘은 ORPHANED로 돌린 뒤 회원을 지운다")
    void deletesLinkedRowsBeforeUser() {
        /* given */
        User user = User.builder().id(USER_ID).loginId("u1").nickname("하나").useYn("Y").build();
        given(userRepository.findById(USER_ID)).willReturn(Optional.of(user));

        /* when */
        service.deleteUser(USER_ID);

        /* then */
        InOrder order = inOrder(userOauthRepository, refreshTokenRepository, userPreferenceRepository, userAppIconRepository, userRepository);
        order.verify(userOauthRepository).deleteAllByUserId(USER_ID);
        order.verify(refreshTokenRepository).deleteAllByUserId(USER_ID);
        order.verify(userPreferenceRepository).deleteAllByUserId(USER_ID);
        order.verify(userAppIconRepository).orphanAllByUserId(eq(USER_ID), eq("ACTIVE"), eq("ORPHANED"), any(LocalDateTime.class));
        order.verify(userRepository).delete(user);
        verify(userRoleRepository).deleteByUserId(USER_ID);
    }

    @Test
    @DisplayName("없는 회원이면 아무것도 지우지 않는다")
    void missingUserDeletesNothing() {
        /* given */
        given(userRepository.findById(USER_ID)).willReturn(Optional.empty());

        /* when, then */
        assertThatThrownBy(() -> service.deleteUser(USER_ID)).isInstanceOf(ZemnnniException.class);
        verify(userOauthRepository, never()).deleteAllByUserId(anyString());
        verify(refreshTokenRepository, never()).deleteAllByUserId(anyString());
    }
}
