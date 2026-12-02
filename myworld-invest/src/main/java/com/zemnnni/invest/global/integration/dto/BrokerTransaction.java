/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerTransaction
 * @작성일 : 2026-06-15
 * @설명 : 브로커 공통 거래내역 DTO
 */
package com.zemnnni.invest.global.integration.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;
import java.time.LocalDate;

@Getter
@Builder
public class BrokerTransaction {
    private LocalDate tradeDate;
    private String stockCode;
    private String stockName;
    private String tradeType;       /* BUY, SELL */
    private String currency;        /* KRW | USD */
    private long quantity;
    private BigDecimal price;
    private BigDecimal amount;
    private BigDecimal fee;
}
