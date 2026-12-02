/**
 * @작성자 : jaemin.shin
 * @파일명 : OrderController
 * @작성일 : 2026-06-19
 * @설명 : 주식 매수/매도 주문 API
 */
package com.zemnnni.invest.domain.order.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.order.dto.OrderRequest;
import com.zemnnni.invest.domain.order.dto.OrderResponse;
import com.zemnnni.invest.domain.order.service.OrderService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/orders")
public class OrderController {

    private final OrderService orderService;

    public OrderController(OrderService orderService) {
        this.orderService = orderService;
    }

    /* 주식 매수/매도 주문 */
    @PostMapping
    public ApiResponse<OrderResponse> placeOrder(@AuthenticationPrincipal final AuthUser authUser, @RequestBody OrderRequest request) {
        log.info("[OrderController] 주문 요청 — userId: {}, brokerKeyId: {}, stock: {}, type: {}",
                authUser.getId(), request.getBrokerKeyId(), request.getStockCode(), request.getOrderType());
        return ApiResponse.success(orderService.placeOrder(authUser.getId(), request));
    }
}
