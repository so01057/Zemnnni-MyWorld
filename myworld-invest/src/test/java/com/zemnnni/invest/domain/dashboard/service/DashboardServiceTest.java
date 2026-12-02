/* ==========================================================================
   [myworld-invest] 대시보드 집계 단위 테스트 (DashboardServiceTest.java)
   여러 증권사 잔고를 합치고 비중, 수익률, 정렬을 응답에서 계산하는지 확인한다.
   ========================================================================== */

package com.zemnnni.invest.domain.dashboard.service;

import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import com.zemnnni.invest.domain.broker.service.BrokerKeyService;
import com.zemnnni.invest.domain.dashboard.dto.DashboardResponse;
import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.BrokerClientFactory;
import com.zemnnni.invest.global.integration.dto.BrokerBalance;
import com.zemnnni.invest.global.integration.dto.BrokerPosition;
import com.zemnnni.invest.global.integration.dto.BrokerTransaction;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.math.BigDecimal;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verifyNoInteractions;

@ExtendWith(MockitoExtension.class)
class DashboardServiceTest {

    @Mock
    private BrokerKeyService brokerKeyService;

    @Mock
    private BrokerClientFactory brokerClientFactory;

    @Mock
    private BrokerClient kis;

    @Mock
    private BrokerClient toss;

    @Mock
    private BrokerClient kiwoom;

    @InjectMocks
    private DashboardService service;

    private static BigDecimal n(String v) {
        return new BigDecimal(v);
    }

    private static void assertAmount(String expected, BigDecimal actual) {
        assertEquals(0, n(expected).compareTo(actual), () -> "expected " + expected + " but was " + actual);
    }

    private static UserBrokerKey key(String id, String broker, String nickname) {
        return UserBrokerKey.builder().id(id).brokerCode(broker).nickname(nickname).appKey("k").appSecret("s").accountNo("a").build();
    }

    private static BrokerTransaction tx(LocalDate date, String code) {
        return BrokerTransaction.builder().tradeDate(date).stockCode(code).tradeType("BUY").quantity(1).price(n("1")).amount(n("1")).build();
    }

    @Test
    @DisplayName("증권사 키가 없으면 빈 대시보드, 증권사는 부르지 않는다")
    void noKeys() {
        given(brokerKeyService.getDecryptedKeys("u1")).willReturn(List.of());

        DashboardResponse res = service.buildDashboard("u1");

        assertFalse(res.isHasKeys());
        verifyNoInteractions(brokerClientFactory);
    }

    @Test
    @DisplayName("두 증권사를 합쳐 합계, 국내·해외 손익, 비중, 정렬을 계산하고 실패한 증권사는 건너뛴다")
    void aggregatesBrokers() {
        given(brokerKeyService.getDecryptedKeys("u1")).willReturn(List.of(
                key("k1", "KIS", "메인"), key("k2", "TOSS", " "), key("k3", "KIWOOM", null)));
        given(brokerClientFactory.get("KIS")).willReturn(kis);
        given(brokerClientFactory.get("TOSS")).willReturn(toss);
        given(brokerClientFactory.get("KIWOOM")).willReturn(kiwoom);

        given(kis.fetchBalance(anyString(), anyString(), anyString())).willReturn(BrokerBalance.builder()
                .totalEvaluationAmount(n("600000")).totalPurchaseAmount(n("500000")).totalProfitAmount(n("100000"))
                .domesticEvaluationKrw(n("600000")).domesticPurchaseKrw(n("500000"))
                .positions(List.of(BrokerPosition.builder().stockCode("005930").market("KR").quantity(10)
                        .evaluationAmount(n("600000")).build()))
                .build());
        given(kis.fetchTransactions(anyString(), anyString(), anyString()))
                .willReturn(List.of(tx(LocalDate.of(2026, 11, 1), "005930"), tx(LocalDate.of(2026, 11, 20), "005930")));

        given(toss.fetchBalance(anyString(), anyString(), anyString())).willReturn(BrokerBalance.builder()
                .totalEvaluationAmount(n("400000")).totalPurchaseAmount(n("500000")).totalProfitAmount(n("-100000"))
                .foreignEvaluationUsd(n("300")).foreignEvaluationKrw(n("400000")).foreignPurchaseKrw(n("500000"))
                .usdKrwRate(n("1333.33"))
                .positions(List.of(BrokerPosition.builder().stockCode("AAPL").market("US").currency("USD").quantity(2)
                        .evaluationAmount(n("300")).evaluationAmountKrw(n("400000")).build()))
                .build());
        given(toss.fetchTransactions(anyString(), anyString(), anyString()))
                .willReturn(List.of(tx(LocalDate.of(2026, 11, 10), "AAPL")));

        given(kiwoom.fetchBalance(anyString(), anyString(), anyString())).willThrow(new IllegalStateException("timeout"));

        DashboardResponse res = service.buildDashboard("u1");

        assertTrue(res.isHasKeys());
        assertAmount("1000000", res.getTotalEvaluation());
        assertAmount("1000000", res.getTotalPurchase());
        assertAmount("0", res.getTotalProfitRate());
        assertAmount("100000", res.getDomesticProfitKrw());
        assertAmount("20", res.getDomesticProfitRate());
        assertAmount("-100000", res.getForeignProfitKrw());
        assertAmount("-20", res.getForeignProfitRate());
        assertAmount("1333.33", res.getUsdKrwRate());

        assertEquals(List.of("005930", "AAPL"), res.getPositions().stream().map(DashboardResponse.PositionItem::getStockCode).toList());
        assertAmount("60", res.getPositions().get(0).getWeight());
        assertAmount("40", res.getPositions().get(1).getWeight());
        assertAmount("600000", res.getPositions().get(0).getEvaluationAmountKrw());
        assertEquals("KRW", res.getPositions().get(0).getCurrency());

        assertEquals(List.of("메인", "TOSS"), res.getBrokerAssets().stream().map(DashboardResponse.BrokerAssetItem::getAccountNickname).toList());
        assertAmount("60", res.getBrokerAssets().get(0).getWeight());
        assertAmount("40", res.getBrokerAssets().get(1).getWeight());

        assertEquals(List.of("2026-11-20", "2026-11-10", "2026-11-01"),
                res.getTransactions().stream().map(DashboardResponse.TransactionItem::getTradeDate).toList());
    }

    @Test
    @DisplayName("거래내역은 최신 50건만, 평가금액이 0이면 비중은 0")
    void limitsTransactionsAndHandlesZeroTotal() {
        given(brokerKeyService.getDecryptedKeys("u1")).willReturn(List.of(key("k1", "KIS", "메인")));
        given(brokerClientFactory.get("KIS")).willReturn(kis);
        given(kis.fetchBalance(anyString(), anyString(), anyString())).willReturn(BrokerBalance.builder()
                .totalEvaluationAmount(BigDecimal.ZERO)
                .positions(List.of(BrokerPosition.builder().stockCode("X").quantity(0).evaluationAmount(BigDecimal.ZERO).build()))
                .build());
        List<BrokerTransaction> many = new ArrayList<>();
        for (int i = 0; i < 60; i++) {
            many.add(tx(LocalDate.of(2026, 1, 1).plusDays(i), "X"));
        }
        given(kis.fetchTransactions(anyString(), anyString(), anyString())).willReturn(many);

        DashboardResponse res = service.buildDashboard("u1");

        assertEquals(50, res.getTransactions().size());
        assertEquals("2026-03-01", res.getTransactions().get(0).getTradeDate());
        assertEquals("2026-01-11", res.getTransactions().get(49).getTradeDate());
        assertAmount("0", res.getPositions().get(0).getWeight());
        assertAmount("0", res.getBrokerAssets().get(0).getWeight());
        assertAmount("0", res.getTotalProfitRate());
    }
}
