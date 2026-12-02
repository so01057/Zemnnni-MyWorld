/**
 * @작성자 : jaemin.shin
 * @파일명 : DashboardService
 * @작성일 : 2026-06-15
 * @설명 : 사용자의 전체 증권사 데이터를 집계하여 대시보드 응답 생성
 */
package com.zemnnni.invest.domain.dashboard.service;

import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import com.zemnnni.invest.domain.broker.service.BrokerKeyService;
import com.zemnnni.invest.domain.dashboard.dto.DashboardResponse;
import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.BrokerClientFactory;
import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerPosition;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;
import com.zemnnni.invest.global.constants.Currency;
import lombok.extern.slf4j.Slf4j;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.List;

@Slf4j
public class DashboardService {

    private final BrokerKeyService brokerKeyService;
    private final BrokerClientFactory brokerClientFactory;

    public DashboardService(BrokerKeyService brokerKeyService, BrokerClientFactory brokerClientFactory) {
        this.brokerKeyService = brokerKeyService;
        this.brokerClientFactory = brokerClientFactory;
    }

    public DashboardResponse buildDashboard(String userId) {
        List<UserBrokerKey> keys = brokerKeyService.getDecryptedKeys(userId);

        if (keys.isEmpty()) {
            return emptyResponse(false);
        }

        List<DashboardResponse.PositionItem>     allPositions    = new ArrayList<>();
        List<DashboardResponse.TransactionItem>  allTransactions = new ArrayList<>();
        List<DashboardResponse.BrokerAssetItem>  brokerAssets    = new ArrayList<>();

        BigDecimal totalEvaluation      = BigDecimal.ZERO;
        BigDecimal totalPurchase        = BigDecimal.ZERO;
        BigDecimal totalProfit          = BigDecimal.ZERO;
        BigDecimal domesticEvalKrw      = BigDecimal.ZERO;
        BigDecimal domesticPurchaseKrw  = BigDecimal.ZERO;
        BigDecimal foreignEvalUsd       = BigDecimal.ZERO;
        BigDecimal foreignEvalKrw       = BigDecimal.ZERO;
        BigDecimal foreignPurchaseKrw   = BigDecimal.ZERO;
        BigDecimal appliedUsdKrwRate    = BigDecimal.ZERO;

        for (UserBrokerKey key : keys) {
            try {
                BrokerClient client = brokerClientFactory.get(key.getBrokerCode());
                BrokerBalance balance = client.fetchBalance(key.getAppKey(), key.getAppSecret(), key.getAccountNo());
                List<BrokerTransaction> txList = client.fetchTransactions(key.getAppKey(), key.getAppSecret(), key.getAccountNo());

                /* 전체 합계 */
                totalEvaluation  = totalEvaluation.add(safe(balance.getTotalEvaluationAmount()));
                totalPurchase    = totalPurchase.add(safe(balance.getTotalPurchaseAmount()));
                totalProfit      = totalProfit.add(safe(balance.getTotalProfitAmount()));

                /* 국내 / 해외 분리 합계 */
                domesticEvalKrw    = domesticEvalKrw.add(safe(balance.getDomesticEvaluationKrw()));
                domesticPurchaseKrw = domesticPurchaseKrw.add(safe(balance.getDomesticPurchaseKrw()));
                foreignEvalUsd     = foreignEvalUsd.add(safe(balance.getForeignEvaluationUsd()));
                foreignEvalKrw     = foreignEvalKrw.add(safe(balance.getForeignEvaluationKrw()));
                foreignPurchaseKrw = foreignPurchaseKrw.add(safe(balance.getForeignPurchaseKrw()));

                if (balance.getUsdKrwRate() != null
                        && balance.getUsdKrwRate().compareTo(BigDecimal.ZERO) > 0) {
                    appliedUsdKrwRate = balance.getUsdKrwRate(); /* 마지막 브로커 환율 사용 */
                }

                String displayName = (key.getNickname() != null && !key.getNickname().isBlank())
                        ? key.getNickname()
                        : key.getBrokerCode();

                /* 계좌별 요약 */
                brokerAssets.add(DashboardResponse.BrokerAssetItem.builder()
                        .keyId(key.getId())
                        .accountNickname(displayName)
                        .brokerCode(key.getBrokerCode())
                        .evaluationAmount(safe(balance.getTotalEvaluationAmount()))
                        .weight(BigDecimal.ZERO) /* 아래에서 계산 */
                        .build());

                /* 보유 종목 */
                for (BrokerPosition pos : balance.getPositions()) {
                    BigDecimal evalKrw = pos.getEvaluationAmountKrw() != null
                            ? pos.getEvaluationAmountKrw()
                            : pos.getEvaluationAmount();
                    allPositions.add(DashboardResponse.PositionItem.builder()
                            .keyId(key.getId())
                            .accountNickname(displayName)
                            .stockCode(pos.getStockCode())
                            .stockName(pos.getStockName())
                            .market(pos.getMarket())
                            .currency(pos.getCurrency() != null ? pos.getCurrency() : Currency.KRW.value())
                            .quantity(pos.getQuantity())
                            .avgPrice(pos.getAvgPrice())
                            .currentPrice(pos.getCurrentPrice())
                            .evaluationAmount(pos.getEvaluationAmount())
                            .evaluationAmountKrw(evalKrw)
                            .profitAmount(pos.getProfitAmount())
                            .profitRate(pos.getProfitRate())
                            .weight(BigDecimal.ZERO) /* 아래에서 계산 */
                            .brokerCode(key.getBrokerCode())
                            .build());
                }

                /* 거래내역 */
                for (BrokerTransaction tx : txList) {
                    allTransactions.add(DashboardResponse.TransactionItem.builder()
                            .keyId(key.getId())
                            .accountNickname(displayName)
                            .tradeDate(tx.getTradeDate().toString())
                            .stockCode(tx.getStockCode())
                            .stockName(tx.getStockName())
                            .tradeType(tx.getTradeType())
                            .currency(tx.getCurrency() != null ? tx.getCurrency() : Currency.KRW.value())
                            .quantity(tx.getQuantity())
                            .price(tx.getPrice())
                            .amount(tx.getAmount())
                            .brokerCode(key.getBrokerCode())
                            .build());
                }

                log.info("[DashboardService] {} ({}) 데이터 수집 완료 — 보유종목: {}개", displayName, key.getBrokerCode(), balance.getPositions().size());

            } catch (Exception e) {
                log.error("[DashboardService] {} 데이터 수집 실패: {}", key.getBrokerCode(), e.getMessage());
            }
        }

        /* 종목별 비중 (원화 환산 기준) */
        BigDecimal finalTotalEval = totalEvaluation;
        List<DashboardResponse.PositionItem> positionsWithWeight = allPositions.stream()
                .map(pos -> {
                    BigDecimal weight = finalTotalEval.compareTo(BigDecimal.ZERO) == 0
                            ? BigDecimal.ZERO
                            : pos.getEvaluationAmountKrw()
                                    .multiply(BigDecimal.valueOf(100))
                                    .divide(finalTotalEval, 2, RoundingMode.HALF_UP);
                    return DashboardResponse.PositionItem.builder()
                            .keyId(pos.getKeyId())
                            .accountNickname(pos.getAccountNickname())
                            .stockCode(pos.getStockCode())
                            .stockName(pos.getStockName())
                            .market(pos.getMarket())
                            .currency(pos.getCurrency())
                            .quantity(pos.getQuantity())
                            .avgPrice(pos.getAvgPrice())
                            .currentPrice(pos.getCurrentPrice())
                            .evaluationAmount(pos.getEvaluationAmount())
                            .evaluationAmountKrw(pos.getEvaluationAmountKrw())
                            .profitAmount(pos.getProfitAmount())
                            .profitRate(pos.getProfitRate())
                            .weight(weight)
                            .brokerCode(pos.getBrokerCode())
                            .build();
                })
                .sorted((a, b) -> b.getEvaluationAmountKrw().compareTo(a.getEvaluationAmountKrw()))
                .toList();

        /* 계좌별 비중 */
        List<DashboardResponse.BrokerAssetItem> brokerAssetsWithWeight = brokerAssets.stream()
                .map(ba -> {
                    BigDecimal weight = finalTotalEval.compareTo(BigDecimal.ZERO) == 0
                            ? BigDecimal.ZERO
                            : ba.getEvaluationAmount().multiply(BigDecimal.valueOf(100)).divide(finalTotalEval, 2, RoundingMode.HALF_UP);
                    return DashboardResponse.BrokerAssetItem.builder()
                            .keyId(ba.getKeyId())
                            .accountNickname(ba.getAccountNickname())
                            .brokerCode(ba.getBrokerCode())
                            .evaluationAmount(ba.getEvaluationAmount())
                            .weight(weight)
                            .build();
                }).toList();

        /* 총 수익률 */
        BigDecimal totalProfitRate = totalPurchase.compareTo(BigDecimal.ZERO) == 0
                ? BigDecimal.ZERO
                : totalProfit.multiply(BigDecimal.valueOf(100)).divide(totalPurchase, 2, RoundingMode.HALF_UP);

        /* 국내 손익 */
        BigDecimal domesticProfitKrw = domesticEvalKrw.subtract(domesticPurchaseKrw);
        BigDecimal domesticProfitRate = domesticPurchaseKrw.compareTo(BigDecimal.ZERO) == 0
                ? BigDecimal.ZERO
                : domesticProfitKrw.multiply(BigDecimal.valueOf(100)).divide(domesticPurchaseKrw, 2, RoundingMode.HALF_UP);

        /* 해외 손익 (원화 환산 기준) */
        BigDecimal foreignProfitKrw = foreignEvalKrw.subtract(foreignPurchaseKrw);
        BigDecimal foreignProfitRate = foreignPurchaseKrw.compareTo(BigDecimal.ZERO) == 0
                ? BigDecimal.ZERO
                : foreignProfitKrw.multiply(BigDecimal.valueOf(100)).divide(foreignPurchaseKrw, 2, RoundingMode.HALF_UP);

        /* 거래내역 날짜 내림차순 상위 50건 */
        List<DashboardResponse.TransactionItem> recentTx = allTransactions.stream()
                .sorted((a, b) -> b.getTradeDate().compareTo(a.getTradeDate()))
                .limit(50)
                .toList();

        return DashboardResponse.builder()
                .hasKeys(true)
                .totalEvaluation(totalEvaluation)
                .totalPurchase(totalPurchase)
                .totalProfit(totalProfit)
                .totalProfitRate(totalProfitRate)
                .domesticEvaluationKrw(domesticEvalKrw)
                .domesticPurchaseKrw(domesticPurchaseKrw)
                .domesticProfitKrw(domesticProfitKrw)
                .domesticProfitRate(domesticProfitRate)
                .foreignEvaluationUsd(foreignEvalUsd)
                .foreignEvaluationKrw(foreignEvalKrw)
                .foreignPurchaseKrw(foreignPurchaseKrw)
                .foreignProfitKrw(foreignProfitKrw)
                .foreignProfitRate(foreignProfitRate)
                .usdKrwRate(appliedUsdKrwRate)
                .positions(positionsWithWeight)
                .transactions(recentTx)
                .brokerAssets(brokerAssetsWithWeight)
                .build();
    }

    private BigDecimal safe(BigDecimal v) {
        return v != null ? v : BigDecimal.ZERO;
    }

    private DashboardResponse emptyResponse(boolean hasKeys) {
        return DashboardResponse.builder()
                .hasKeys(hasKeys)
                .totalEvaluation(BigDecimal.ZERO)
                .totalPurchase(BigDecimal.ZERO)
                .totalProfit(BigDecimal.ZERO)
                .totalProfitRate(BigDecimal.ZERO)
                .domesticEvaluationKrw(BigDecimal.ZERO)
                .domesticPurchaseKrw(BigDecimal.ZERO)
                .domesticProfitKrw(BigDecimal.ZERO)
                .domesticProfitRate(BigDecimal.ZERO)
                .foreignEvaluationUsd(BigDecimal.ZERO)
                .foreignEvaluationKrw(BigDecimal.ZERO)
                .foreignPurchaseKrw(BigDecimal.ZERO)
                .foreignProfitKrw(BigDecimal.ZERO)
                .foreignProfitRate(BigDecimal.ZERO)
                .usdKrwRate(BigDecimal.ZERO)
                .positions(List.of())
                .transactions(List.of())
                .brokerAssets(List.of())
                .build();
    }
}
