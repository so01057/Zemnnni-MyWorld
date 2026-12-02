package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import org.springframework.data.jpa.repository.JpaRepository;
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
}
