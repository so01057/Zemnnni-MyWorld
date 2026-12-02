/**
 * @작성자 : jaemin.shin
 * @파일명 : OrderResponse
 * @작성일 : 2026-06-19
 * @설명 : 주식 주문 결과 응답 DTO
 */
package com.zemnnni.invest.domain.order.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;
import java.time.LocalDateTime;

@Getter
@Builder
public class OrderResponse {
    private String orderId;          /* 주문번호 (모의: "MOCK-BROKER-timestamp") */
    private String brokerCode;       /* TOSS | KIS | KIWOOM */
    private String stockCode;
    private String orderType;        /* BUY | SELL */
    private String priceType;        /* MARKET | LIMIT */
    private long quantity;
    private BigDecimal price;
    private String status;           /* MOCK | SUBMITTED | FAILED */
    private String message;
    private LocalDateTime orderedAt;
}
