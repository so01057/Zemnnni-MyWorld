/**
 * @작성자 : jaemin.shin
 * @파일명 : DashboardResponse
 * @작성일 : 2026-06-15
 * @설명 : 투자 대시보드 통합 응답 DTO
 */
package com.zemnnni.invest.domain.dashboard.dto;

import lombok.*;

import java.math.BigDecimal;
import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class DashboardResponse {

    /* ── KPI 카드 ── */
    private BigDecimal totalEvaluation;       /* 총 평가금액 (원화) */
    private BigDecimal totalPurchase;         /* 총 매입금액 (원화) */
    private BigDecimal totalProfit;           /* 총 평가손익 (원화) */
    private BigDecimal totalProfitRate;       /* 총 수익률 (%) */

    /* ── 국내 / 해외 분리 KPI ── */
    private BigDecimal domesticEvaluationKrw; /* 국내 평가금액 (원화) */
    private BigDecimal domesticPurchaseKrw;   /* 국내 매입금액 (원화) */
    private BigDecimal domesticProfitKrw;     /* 국내 평가손익 (원화) */
    private BigDecimal domesticProfitRate;    /* 국내 수익률 (%) */
    private BigDecimal foreignEvaluationUsd;  /* 해외 평가금액 (달러 원본) */
    private BigDecimal foreignEvaluationKrw;  /* 해외 평가금액 (원화 환산) */
    private BigDecimal foreignPurchaseKrw;    /* 해외 매입금액 (원화 환산) */
    private BigDecimal foreignProfitKrw;      /* 해외 평가손익 (원화 환산) */
    private BigDecimal foreignProfitRate;     /* 해외 수익률 (%) */
    private BigDecimal usdKrwRate;            /* 적용 환율 (원/달러) */

    /* ── 보유 종목 ── */
    private List<PositionItem> positions;

    /* ── 거래내역 ── */
    private List<TransactionItem> transactions;

    /* ── 계좌별 자산 비중 ── */
    private List<BrokerAssetItem> brokerAssets;

    private boolean hasKeys;                  /* 등록된 API 키 존재 여부 */

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class PositionItem {
        private String keyId;               /* 브로커 키 ID (계좌 식별자) */
        private String accountNickname;     /* 계좌 명칭 (닉네임 미설정 시 브로커 코드로 대체) */
        private String stockCode;
        private String stockName;
        private String market;              /* KR | US */
        private String currency;            /* KRW | USD */
        private long quantity;
        private BigDecimal avgPrice;        /* native currency */
        private BigDecimal currentPrice;    /* native currency */
        private BigDecimal evaluationAmount;    /* native currency */
        private BigDecimal evaluationAmountKrw; /* 원화 환산 (비중/합산용) */
        private BigDecimal profitAmount;        /* native currency */
        private BigDecimal profitRate;
        private BigDecimal weight;              /* 원화 환산 기준 비중 (%) */
        private String brokerCode;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class TransactionItem {
        private String keyId;
        private String accountNickname;
        private String tradeDate;
        private String stockCode;
        private String stockName;
        private String tradeType;
        private String currency;     /* KRW | USD */
        private long quantity;
        private BigDecimal price;
        private BigDecimal amount;
        private String brokerCode;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class BrokerAssetItem {
        private String keyId;
        private String accountNickname;
        private String brokerCode;
        private BigDecimal evaluationAmount;
        private BigDecimal weight;
    }
}
