/* ==========================================================================
   [myworld-auth] 전사 공통 RoleRepository 인터페이스 (RoleRepository.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.Role;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

/**
 * [RoleRepository] 권한 등급(Role) 테이블 데이터 접근용 DAO 인터페이스.
 *
 * <p>JPA 기술을 사용하여 ROLE_USER, ROLE_ADMIN
 * 권한 마스터 정보에 대한 CRUD 기능을 지원합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
@Repository /* 팀 코딩 표준 가이드: DAO 인터페이스에 @Repository 명시 필수 */
public interface RoleRepository extends JpaRepository<Role, String> {

    /**
     * 권한 명칭(예: ROLE_USER)으로 역할을 안전하게 단건 조회합니다.
     *
     * @param roleName 권한 식별 명칭
     * @return 권한 엔티티 래핑 Optional 객체
     */
    Optional<Role> findByRoleName(String roleName);
}
