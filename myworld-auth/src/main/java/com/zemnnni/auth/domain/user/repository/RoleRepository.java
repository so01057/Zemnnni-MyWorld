/* ==========================================================================
   [myworld-auth] 전사 공통 RoleRepository 인터페이스 (RoleRepository.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.Role;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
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

    /* 그 역할을 가진 회원 수를 줄이는 일을 차례로 처리하려고 역할 행을 트랜잭션이 끝날 때까지 잠그고 그 id를 돌려준다. 사용자 행을 잠근 다음에 부른다.
       NO KEY라서 그 역할을 새로 주는 일(auth_user_roles의 외래 키 확인)은 이 잠금을 기다리지 않는다 */
    @Query(value = "SELECT r.id FROM auth_roles r WHERE r.role_name = :roleName FOR NO KEY UPDATE", nativeQuery = true)
    Optional<String> lockIdByRoleName(@Param("roleName") String roleName);
}
