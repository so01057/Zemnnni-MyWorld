/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerPosition
 * @작성일 : 2026-06-15
 * @설명 : 브로커 공통 보유 종목 DTO
 */
package com.zemnnni.invest.global.integration.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;

@Getter
@Builder
public class BrokerPosition {
    private String stockCode;
    private String stockName;
    private String market;               /* KR | US */
    private String currency;             /* KRW | USD */
    private long quantity;
    private BigDecimal avgPrice;         /* 평균단가 (native currency) */
    private BigDecimal currentPrice;     /* 현재가 (native currency) */
    private BigDecimal evaluationAmount; /* 평가금액 (native currency) */
    private BigDecimal evaluationAmountKrw; /* 평가금액 (원화 환산, 비중 계산용) */
    private BigDecimal profitAmount;     /* 평가손익 (native currency) */
    private BigDecimal profitRate;       /* 수익률 (%) */
}
