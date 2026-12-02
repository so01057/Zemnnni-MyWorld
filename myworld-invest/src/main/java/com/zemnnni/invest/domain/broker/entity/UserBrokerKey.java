/**
 * @작성자 : jaemin.shin
 * @파일명 : UserBrokerKey
 * @작성일 : 2026-06-15
 * @설명 : 사용자별 증권사 API 키 엔티티 (appKey/appSecret AES-256 암호화 저장)
 *         한 사용자가 동일 증권사에 여러 계좌를 보유할 수 있어 (userId, brokerCode) 유니크 제약 제거.
 */
package com.zemnnni.invest.domain.broker.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_user_broker_key")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserBrokerKey {

    @Id
    @Column(length = 26, nullable = false)
    private String id;

    @Column(name = "user_id", length = 26, nullable = false)
    private String userId;

    @Column(name = "broker_code", length = 20, nullable = false)
    private String brokerCode;

    /* AES-256-GCM 암호화 저장 */
    @Column(name = "app_key", length = 1000, nullable = false)
    private String appKey;

    /* AES-256-GCM 암호화 저장 */
    @Column(name = "app_secret", length = 1000, nullable = false)
    private String appSecret;

    /* 계좌번호 (KIS 등 일부 브로커에서 필요) */
    @Column(name = "account_no", length = 50)
    private String accountNo;

    /* 사용자 지정 계좌 명칭 (예: 토스 ISA 계좌, 토스 연금저축) */
    @Column(name = "nickname", length = 100)
    private String nickname;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    @Column(name = "create_dt", nullable = false)
    private LocalDateTime createDt;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
