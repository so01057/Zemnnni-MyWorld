/* ==========================================================================
   [myworld-auth] 전사 공통 UserRoleRepository 인터페이스 (UserRoleRepository.java)
   ========================================================================== */

package com.zemnnni.auth.domain.user.repository;

import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import com.zemnnni.auth.domain.user.entity.UserRole;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

/**
 * [UserRoleRepository] 유저와 권한 간의 다대다 매핑(UserRole) 테이블 데이터 접근용 DAO 인터페이스.
 *
 * <p>특정 유저에게 역할을 매핑, 갱신, 삭제하는 비즈니스 통신을 지원합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
@Repository /* 팀 코딩 표준 가이드: DAO 인터페이스에 @Repository 명시 필수 */
public interface UserRoleRepository extends JpaRepository<UserRole, String> {

    /**
     * 유저 식별자 ID로 해당 유저의 권한 매핑 정보를 조회합니다.
     *
     * @param userId 회원 고유 식별 ID (ULID)
     * @return 유저 권한 매핑 정보 래핑 Optional 객체
     */
    Optional<UserRole> findByUserId(String userId);

    /**
     * 유저 식별자 ID로 해당 유저의 모든 매핑 정보를 일괄 리스트 조회합니다.
     *
     * @param userId 회원 고유 식별 ID (ULID)
     * @return 유저 권한 매핑 목록 리스트
     */
    List<UserRole> findAllByUserId(String userId);

    /**
     * 유저 식별자 ID에 묶인 매핑 관계를 데이터베이스에서 강제 물리 삭제합니다.
     *
     * @param userId 회원 고유 식별 ID (ULID)
     */
    void deleteByUserId(String userId);

    /* 해당 역할을 가진 회원 수(한 회원이 같은 역할을 두 번 가져도 한 번) */
    @Query("SELECT COUNT(DISTINCT ur.userId) FROM UserRole ur WHERE ur.roleId = :roleId")
    long countDistinctUsersByRoleId(@Param("roleId") String roleId);

    /* 해당 역할을 가진 회원 가운데 그 회원을 뺀 수. 사용 여부가 useYn이고 상태가 excludedStatus가 아닌 계정만 센다 */
    @Query("SELECT COUNT(DISTINCT u.id) FROM User u, UserRole ur WHERE ur.userId = u.id AND ur.roleId = :roleId "
            + "AND u.id <> :userId AND u.useYn = :useYn AND u.status <> :excludedStatus")
    long countOtherUsersByRoleId(@Param("roleId") String roleId, @Param("userId") String userId,
                                 @Param("useYn") String useYn, @Param("excludedStatus") String excludedStatus);
}
