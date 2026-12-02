package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.UserPreference;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

/**
 * [UserPreferenceRepository] 사용자 글로벌 개인화 설정 데이터 접근용 DAO 인터페이스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Repository
public interface UserPreferenceRepository extends JpaRepository<UserPreference, String> {

    /**
     * 특정 사용자 ID의 개인화 설정 도메인을 조회합니다.
     *
     * @param userId 회원 고유 ID
     * @return 개인화 설정 엔티티 Optional
     */
    Optional<UserPreference> findByUserId(String userId);

    void deleteAllByUserId(String userId);
}
