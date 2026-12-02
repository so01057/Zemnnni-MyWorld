/**
 * @작성자 : jaemin.shin
 * @파일명 : OrderService
 * @작성일 : 2026-06-19
 * @설명 : 주식 매수/매도 주문 서비스
 *         invest.trading.enabled=false(기본) 시 실제 API 호출 없이 MOCK 응답 반환
 *         true로 변경 시 각 증권사 API 실호출 (각 BrokerClient.placeOrder TODO 주석 해제 필요)
 */
package com.zemnnni.invest.domain.order.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.invest.domain.broker.entity.UserBrokerKey;
import com.zemnnni.invest.domain.broker.repository.UserBrokerKeyRepository;
import com.zemnnni.invest.domain.order.dto.OrderRequest;
import com.zemnnni.invest.domain.order.dto.OrderResponse;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import com.zemnnni.invest.global.integration.BrokerClient;
import com.zemnnni.invest.global.integration.BrokerClientFactory;
import com.zemnnni.invest.global.integration.dto.BrokerOrderResult;
import com.zemnnni.common.util.EncryptionUtil;
import lombok.extern.slf4j.Slf4j;

import java.math.BigDecimal;
import java.time.LocalDateTime;

@Slf4j
public class OrderService {

    private final UserBrokerKeyRepository userBrokerKeyRepository;
    private final BrokerClientFactory brokerClientFactory;
    private final EncryptionUtil encryptionUtil;
    private final boolean tradingEnabled;

    public OrderService(UserBrokerKeyRepository userBrokerKeyRepository,
                        BrokerClientFactory brokerClientFactory,
                        EncryptionUtil encryptionUtil,
                        boolean tradingEnabled) {
        this.userBrokerKeyRepository = userBrokerKeyRepository;
        this.brokerClientFactory     = brokerClientFactory;
        this.encryptionUtil          = encryptionUtil;
        this.tradingEnabled          = tradingEnabled;
        log.info("[OrderService] 초기화 — 실제 거래 활성: {}", tradingEnabled);
    }

    public OrderResponse placeOrder(String userId, OrderRequest request) {
        UserBrokerKey key = userBrokerKeyRepository.findById(request.getBrokerKeyId())
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.BROKER_KEY_NOT_FOUND));

        if (!key.getUserId().equals(userId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
        if (!YnUtils.Y.equals(key.getUseYn())) {
            throw new ZemnnniException(InvestErrorCode.BROKER_KEY_INACTIVE);
        }

        String stockCode = request.getStockCode();
        String orderType = request.getOrderType();
        String priceType = request.getPriceType() != null ? request.getPriceType() : "LIMIT";
        long quantity    = request.getQuantity();
        BigDecimal price = request.getPrice() != null ? request.getPrice() : BigDecimal.ZERO;

        if (!"BUY".equals(orderType) && !"SELL".equals(orderType)) {
            throw new ZemnnniException(InvestErrorCode.ORDER_TYPE_INVALID);
        }
        if (quantity <= 0) {
            throw new ZemnnniException(InvestErrorCode.ORDER_QUANTITY_INVALID);
        }

        log.info("[OrderService] 주문 요청 — userId: {}, broker: {}, stock: {}, type: {}, qty: {}, price: {}, tradingEnabled: {}",
                userId, key.getBrokerCode(), stockCode, orderType, quantity, price, tradingEnabled);

        if (!tradingEnabled) {
            log.warn("[OrderService] 실제 거래 비활성 — 모의 응답 반환");
            return OrderResponse.builder()
                    .orderId("MOCK-" + key.getBrokerCode() + "-" + System.currentTimeMillis())
                    .brokerCode(key.getBrokerCode())
                    .stockCode(stockCode)
                    .orderType(orderType)
                    .priceType(priceType)
                    .quantity(quantity)
                    .price(price)
                    .status("MOCK")
                    .message("모의 주문 처리됨 (실제 거래 비활성 — invest.trading.enabled=false)")
                    .orderedAt(LocalDateTime.now())
                    .build();
        }

        BrokerClient client = brokerClientFactory.get(key.getBrokerCode());
        String decryptedKey    = encryptionUtil.decrypt(key.getAppKey());
        String decryptedSecret = encryptionUtil.decrypt(key.getAppSecret());

        BrokerOrderResult result = client.placeOrder(
                decryptedKey, decryptedSecret, key.getAccountNo(),
                stockCode, orderType, priceType, quantity, price
        );

        log.info("[OrderService] 주문 결과 — broker: {}, orderId: {}, status: {}",
                key.getBrokerCode(), result.getOrderId(), result.getStatus());

        return OrderResponse.builder()
                .orderId(result.getOrderId())
                .brokerCode(key.getBrokerCode())
                .stockCode(stockCode)
                .orderType(orderType)
                .priceType(priceType)
                .quantity(quantity)
                .price(price)
                .status(result.getStatus())
                .message(result.getMessage())
                .orderedAt(LocalDateTime.now())
                .build();
    }
}
