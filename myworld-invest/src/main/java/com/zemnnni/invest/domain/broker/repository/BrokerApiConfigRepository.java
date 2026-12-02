/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerApiConfigRepository
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 설정 레포지토리
 */
package com.zemnnni.invest.domain.broker.repository;

import com.zemnnni.invest.domain.broker.entity.BrokerApiConfig;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;
import java.util.Optional;

public interface BrokerApiConfigRepository extends JpaRepository<BrokerApiConfig, String> {

    List<BrokerApiConfig> findByUseYn(String useYn);

    Optional<BrokerApiConfig> findByBrokerCodeAndApiType(String brokerCode, String apiType);
}
