package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : UserRoleResolverTest
 * @작성일 : 2026-10-28
 * @설명 : 대표 역할 판정 — 여러 역할이면 우선순위가 높은 것, 없거나 알 수 없는 역할뿐이면 USER (U-1).
 *        이전에는 회원 조회가 역할 하나만 조회해, 역할이 둘인 계정에서 로그인 토큰과 다른 역할을 보이거나 예외가 날 수 있었다.
 */
@ExtendWith(MockitoExtension.class)
class UserRoleResolverTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock private UserRoleRepository userRoleRepository;
    @Mock private RoleRepository roleRepository;

    @InjectMocks
    private UserRoleResolver resolver;

    private void userHasRoles(final String... roleNames) {
        List<UserRole> links = new ArrayList<>();
        for (int i = 0; i < roleNames.length; i++) {
            String roleId = "r" + i;
            links.add(UserRole.builder().id("ur" + i).userId(USER_ID).roleId(roleId).build());
            given(roleRepository.findById(roleId)).willReturn(Optional.of(Role.builder().id(roleId).roleName(roleNames[i]).build()));
        }
        given(userRoleRepository.findAllByUserId(USER_ID)).willReturn(links);
    }

    @Test
    @DisplayName("USER와 ADMIN을 함께 가진 계정의 대표 역할은 ADMIN이다(DB 이름의 ROLE_ 접두사는 뗀다)")
    void highestPriorityWins() {
        userHasRoles("ROLE_USER", "ROLE_ADMIN");

        assertThat(resolver.resolvePrimaryRole(USER_ID)).isEqualTo("ADMIN");
    }

    @Test
    @DisplayName("역할이 없거나 알 수 없는 역할뿐이면 USER")
    void defaultsToUser() {
        given(userRoleRepository.findAllByUserId(USER_ID)).willReturn(List.of());
        assertThat(resolver.resolvePrimaryRole(USER_ID)).isEqualTo("USER");

        userHasRoles("ROLE_GHOST");
        assertThat(resolver.resolvePrimaryRole(USER_ID)).isEqualTo("USER");
    }
}
