/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerKeyRequest
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 키 등록/수정 요청 DTO
 */
package com.zemnnni.invest.domain.broker.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class BrokerKeyRequest {
    private String brokerCode;   /* TOSS, KIS, KIWOOM, EBEST */
    private String appKey;
    private String appSecret;
    private String accountNo;    /* KIS 계좌번호 (선택) */
    private String nickname;     /* 사용자 지정 계좌 명칭 (예: 토스 ISA 계좌) */
}
