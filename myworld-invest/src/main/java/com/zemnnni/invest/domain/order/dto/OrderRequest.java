/**
 * @작성자 : jaemin.shin
 * @파일명 : OrderRequest
 * @작성일 : 2026-06-19
 * @설명 : 주식 매수/매도 주문 요청 DTO
 */
package com.zemnnni.invest.domain.order.dto;

import lombok.Getter;
import lombok.NoArgsConstructor;

import java.math.BigDecimal;

@Getter
@NoArgsConstructor
public class OrderRequest {
    private String brokerKeyId;   /* UserBrokerKey ULID — 어느 계좌로 주문할지 */
    private String stockCode;     /* 종목코드 (예: 005930) */
    private String orderType;     /* BUY | SELL */
    private String priceType;     /* MARKET | LIMIT */
    private long quantity;        /* 주문 수량 */
    private BigDecimal price;     /* 주문가 (LIMIT일 때 사용, MARKET이면 0 전달 가능) */
}
