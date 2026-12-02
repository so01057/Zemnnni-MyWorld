package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.AppDefaultIcon;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

/**
 * [AppDefaultIconRepository] 관리자가 앱별로 설정하는 전역 기본 PWA 아이콘 데이터 접근용 DAO 인터페이스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-28
 */
@Repository
public interface AppDefaultIconRepository extends JpaRepository<AppDefaultIcon, String> {

    Optional<AppDefaultIcon> findByAppKey(String appKey);
}
