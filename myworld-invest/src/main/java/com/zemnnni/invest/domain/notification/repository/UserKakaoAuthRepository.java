/**
 * @작성자 : jaemin.shin
 * @파일명 : UserKakaoAuthRepository
 * @작성일 : 2026-07-02
 * @설명 : 유저별 카카오 OAuth 연결 정보 레포지토리
 */
package com.zemnnni.invest.domain.notification.repository;

import com.zemnnni.invest.domain.notification.entity.InvUserKakaoAuth;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;

import java.util.Optional;

public interface UserKakaoAuthRepository extends JpaRepository<InvUserKakaoAuth, String> {

    Optional<InvUserKakaoAuth> findByUserId(String userId);

    @Modifying
    @Query("delete from InvUserKakaoAuth x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
