/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerBalance
 * @작성일 : 2026-06-15
 * @설명 : 브로커 공통 계좌 잔고 요약 DTO
 */
package com.zemnnni.invest.global.integration.dto;

import lombok.Builder;
import lombok.Getter;

import java.math.BigDecimal;
import java.util.List;

@Getter
@Builder
public class BrokerBalance {
    private BigDecimal totalEvaluationAmount;   /* 총 평가금액 (원화 기준) */
    private BigDecimal totalPurchaseAmount;     /* 총 매입금액 (원화 기준) */
    private BigDecimal totalProfitAmount;       /* 총 평가손익 (원화 기준) */
    private BigDecimal totalProfitRate;         /* 총 수익률 (%) */

    /* 국내 / 해외 분리 집계 */
    private BigDecimal domesticEvaluationKrw;  /* 국내 평가금액 (원화) */
    private BigDecimal domesticPurchaseKrw;    /* 국내 매입금액 (원화) */
    private BigDecimal foreignEvaluationUsd;   /* 해외 평가금액 (달러 원본) */
    private BigDecimal foreignEvaluationKrw;   /* 해외 평가금액 (원화 환산) */
    private BigDecimal foreignPurchaseKrw;     /* 해외 매입금액 (원화 환산) */
    private BigDecimal usdKrwRate;             /* 적용 환율 (원/달러) */

    private List<BrokerPosition> positions;
}
