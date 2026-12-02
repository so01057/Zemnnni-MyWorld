package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.UserRole;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.common.auth.RoleCode;
import org.springframework.stereotype.Component;

import java.util.Objects;
import java.util.Optional;

/**
 * @작성자 : zemnnni
 * @파일명 : UserRoleResolver
 * @작성일 : 2026-10-28
 * @설명 : 사용자의 대표 역할(토큰·응답에 싣는 USER/ADMIN) 결정. 역할이 여러 개면 우선순위가 가장 높은 것, 없으면 USER.
 *        알 수 없는 역할명은 무시한다.
 *        로그인(AuthService)·소셜 로그인(OAuthPendingService)·회원 조회(UserService)가 같은 기준을 쓰도록 한 곳에 둔다.
 */
@Component
public class UserRoleResolver {

    private final UserRoleRepository userRoleRepository;
    private final RoleRepository roleRepository;

    public UserRoleResolver(final UserRoleRepository userRoleRepository, final RoleRepository roleRepository) {
        this.userRoleRepository = userRoleRepository;
        this.roleRepository = roleRepository;
    }

    public String resolvePrimaryRole(final String userId) {
        return userRoleRepository.findAllByUserId(userId).stream()
                .map(UserRole::getRoleId)
                .map(roleRepository::findById)
                .flatMap(Optional::stream)
                .map(Role::getRoleName)
                .filter(Objects::nonNull)
                .map(RoleCode::stripPrefix)
                .filter(role -> RoleCode.priorityOf(role) > 0) /* 알 수 없는 역할명은 무시 */
                .max((a, b) -> Integer.compare(RoleCode.priorityOf(a), RoleCode.priorityOf(b)))
                .orElse(RoleCode.USER.value());
    }
}
