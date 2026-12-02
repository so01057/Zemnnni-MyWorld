package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

/**
 * [UserAppIconRepository] 사용자별 · 앱별 커스텀 PWA 아이콘 데이터 접근용 DAO 인터페이스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Repository
public interface UserAppIconRepository extends JpaRepository<UserAppIcon, String> {

    Optional<UserAppIcon> findByUserIdAndAppKeyAndStatus(String userId, String appKey, String status);

    List<UserAppIcon> findByStatusAndOrphanedDtBefore(String status, LocalDateTime cutoff);

    /* 회원 삭제 시 그 회원의 아이콘을 한 번에 ORPHANED로 돌린다. 스토리지 오브젝트는 정리 배치가 지운다 */
    @Modifying
    @Query("UPDATE UserAppIcon i SET i.status = :orphaned, i.orphanedDt = :now WHERE i.userId = :userId AND i.status = :active")
    int orphanAllByUserId(@Param("userId") String userId, @Param("active") String active,
                          @Param("orphaned") String orphaned, @Param("now") LocalDateTime now);
}
