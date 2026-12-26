package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import org.springframework.data.domain.Pageable;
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

    /* 정리 배치 대상: ORPHANED이고 기준 시각이 cutoff보다 앞선 줄.
       기준 시각은 orphanedDt, 없으면 수정일시(상태를 바꾼 저장 시각), 그것도 없으면 등록일시다.
       셋 다 없는 줄도 대상이다: ORPHANED는 ACTIVE로 돌아가지 않고 어디에도 내려 주지 않아, 날짜를 몰라 남겨 두면 영영 남는다.
       기준 시각이 오래된 것부터, 날짜가 없는 줄은 맨 뒤, 같으면 id 순이다. 한 번에 읽는 수는 limit이 정한다(정렬을 싣지 않는다) */
    @Query("SELECT i FROM UserAppIcon i WHERE i.status = :orphaned"
            + " AND (COALESCE(i.orphanedDt, i.modifyDt, i.createDt) IS NULL"
            + " OR COALESCE(i.orphanedDt, i.modifyDt, i.createDt) < :cutoff)"
            + " ORDER BY COALESCE(i.orphanedDt, i.modifyDt, i.createDt) ASC NULLS LAST, i.id ASC")
    List<UserAppIcon> findCleanupTargets(@Param("orphaned") String orphaned, @Param("cutoff") LocalDateTime cutoff, Pageable limit);

    /* 회원 삭제 시 그 회원의 아이콘을 한 번에 ORPHANED로 돌린다. 스토리지 오브젝트는 정리 배치가 지운다 */
    @Modifying
    @Query("UPDATE UserAppIcon i SET i.status = :orphaned, i.orphanedDt = :now WHERE i.userId = :userId AND i.status = :active")
    int orphanAllByUserId(@Param("userId") String userId, @Param("active") String active,
                          @Param("orphaned") String orphaned, @Param("now") LocalDateTime now);
}
