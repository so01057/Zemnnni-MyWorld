/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerClient
 * @작성일 : 2026-06-15
 * @설명 : 증권사별 API 클라이언트 공통 인터페이스
 */
package com.zemnnni.invest.global.integration;

import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerOrderResult;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;

import java.math.BigDecimal;
import java.util.List;

public interface BrokerClient {

    String getBrokerCode();

    /* 계좌 잔고 + 보유 종목 조회 */
    BrokerBalance fetchBalance(String appKey, String appSecret, String accountNo);

    /* 거래내역 조회 (최근 30일) */
    List<BrokerTransaction> fetchTransactions(String appKey, String appSecret, String accountNo);

    /* 주문 실행 (기본: 미구현 반환 — 각 클라이언트에서 오버라이드) */
    default BrokerOrderResult placeOrder(String appKey, String appSecret, String accountNo,
                                         String stockCode, String orderType,
                                         String priceType, long quantity, BigDecimal price) {
        return BrokerOrderResult.builder()
                .orderId("")
                .status("NOT_IMPLEMENTED")
                .message(getBrokerCode() + " 주문 API 미구현")
                .build();
    }
}
