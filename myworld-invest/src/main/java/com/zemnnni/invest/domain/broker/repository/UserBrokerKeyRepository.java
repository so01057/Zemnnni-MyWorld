/**
 * @작성자 : jaemin.shin
 * @파일명 : UserBrokerKeyRepository
 * @작성일 : 2026-06-15
 * @설명 : 사용자 브로커 키 데이터 접근 객체
 */
package com.zemnnni.invest.domain.broker.repository;

import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;
import java.util.Optional;

public interface UserBrokerKeyRepository extends JpaRepository<UserBrokerKey, String> {

    List<UserBrokerKey> findByUserIdAndUseYn(String userId, String useYn);

    Optional<UserBrokerKey> findByUserIdAndBrokerCode(String userId, String brokerCode);
}
