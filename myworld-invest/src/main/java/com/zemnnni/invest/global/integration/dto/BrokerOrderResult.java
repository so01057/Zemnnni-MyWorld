/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerOrderResult
 * @작성일 : 2026-06-19
 * @설명 : 증권사 주문 결과 공통 DTO
 */
package com.zemnnni.invest.global.integration.dto;

import lombok.Builder;
import lombok.Getter;

@Getter
@Builder
public class BrokerOrderResult {
    private String orderId;   /* 증권사 주문번호 (모의: "MOCK-xxxxx") */
    private String status;    /* MOCK | SUBMITTED | FAILED */
    private String message;
}
