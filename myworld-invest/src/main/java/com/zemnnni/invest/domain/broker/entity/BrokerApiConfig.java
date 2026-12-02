/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerApiConfig
 * @작성일 : 2026-06-15
 * @설명 : 증권사별 API 엔드포인트 설정 (경로, 메서드 등을 DB에서 관리)
 */
package com.zemnnni.invest.domain.broker.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_broker_api_config",
        uniqueConstraints = @UniqueConstraint(
                name = "uq_inv_broker_api_config_broker_type",
                columnNames = {"broker_code", "api_type"}))
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class BrokerApiConfig {

    @Id
    @Column(name = "config_id", length = 26, nullable = false)
    private String configId;

    @Column(name = "broker_code", length = 20, nullable = false)
    private String brokerCode;

    /* TOKEN, ACCOUNTS, HOLDINGS, ORDERS, BALANCE, TRANSACTIONS 등 */
    @Column(name = "api_type", length = 50, nullable = false)
    private String apiType;

    @Column(name = "http_method", length = 10, nullable = false)
    private String httpMethod;

    @Column(name = "path", length = 500, nullable = false)
    private String path;

    @Column(name = "description", length = 200)
    private String description;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    @Column(name = "create_dt", nullable = false)
    private LocalDateTime createDt;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
