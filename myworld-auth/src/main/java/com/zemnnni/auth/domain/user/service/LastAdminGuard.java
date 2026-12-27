/**
 * @작성자 : zemnnni
 * @파일명 : LastAdminGuard
 * @작성일 : 2026-12-28
 * @설명 : 관리자가 한 명은 남게 한다(T-142). 역할 낮추기, 사용 여부 끄기, 탈퇴가 바꾸기 전에 부른다.
 *        남은 관리자는 ADMIN 역할이 있고, 사용 여부가 Y이고, 탈퇴하지 않은 계정만 센다.
 *        부르는 쪽이 대상의 사용자 행을 먼저 잠그고, 여기서 auth_roles의 ADMIN 행을 잠근 뒤 센다. 세 곳의 순서가 같아 서로 엇갈려 기다리지 않는다.
 */
package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.RoleCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.YnUtils;
import org.springframework.stereotype.Component;

@Component
public class LastAdminGuard {

    private final RoleRepository roleRepository;
    private final UserRoleRepository userRoleRepository;
    private final UserRoleResolver userRoleResolver;
    private final UserRowLock userRowLock;

    public LastAdminGuard(final RoleRepository roleRepository, final UserRoleRepository userRoleRepository,
                          final UserRoleResolver userRoleResolver, final UserRowLock userRowLock) {
        this.roleRepository = roleRepository;
        this.userRoleRepository = userRoleRepository;
        this.userRoleResolver = userRoleResolver;
        this.userRowLock = userRowLock;
    }

    /**
     * 대상이 마지막 남은 관리자면 거절한다(409 AUTH052). 관리자가 아니거나 이미 꺼진 계정이면 남은 수가 줄지 않으므로 잠그지 않고 지나간다.
     *
     * @param user 사용자 행을 잠근 뒤 읽은 대상
     * @param lockStartedAt 사용자 행을 잠그기 시작한 때(System.nanoTime). 두 잠금을 기다리는 시간의 합에 제한을 둔다
     */
    public void requireAnotherAdmin(final User user, final long lockStartedAt) {
        if (!YnUtils.Y.equals(user.getUseYn())
                || !RoleCode.ADMIN.value().equals(userRoleResolver.resolvePrimaryRole(user.getId()))) {
            return;
        }
        final String adminRoleId = userRowLock.withRemainingWaitLimit(lockStartedAt,
                        () -> roleRepository.lockIdByRoleName(RoleCode.ADMIN.dbName()))
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.ROLE_NOT_FOUND, RoleCode.ADMIN.dbName()));
        final long others = userRoleRepository.countOtherUsersByRoleId(adminRoleId, user.getId(), YnUtils.Y,
                UserWithdrawalService.STATUS_DELETED);
        if (others == 0) {
            throw new ZemnnniException(AuthErrorCode.LAST_ADMIN_REQUIRED);
        }
    }
}
