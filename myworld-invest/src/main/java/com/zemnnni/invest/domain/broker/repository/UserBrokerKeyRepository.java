/**
 * @작성자 : jaemin.shin
 * @파일명 : UserBrokerKeyRepository
 * @작성일 : 2026-06-15
 * @설명 : 사용자 브로커 키 데이터 접근 객체
 */
package com.zemnnni.invest.domain.broker.repository;

import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;

import java.util.List;
import java.util.Optional;

public interface UserBrokerKeyRepository extends JpaRepository<UserBrokerKey, String> {

    List<UserBrokerKey> findByUserIdAndUseYn(String userId, String useYn);

    Optional<UserBrokerKey> findByUserIdAndBrokerCode(String userId, String brokerCode);

    @Modifying
    @Query("delete from UserBrokerKey x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
