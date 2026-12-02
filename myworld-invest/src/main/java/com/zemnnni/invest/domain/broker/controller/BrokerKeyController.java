/**
 * @작성자 : jaemin.shin
 * @파일명 : BrokerKeyController
 * @작성일 : 2026-06-15
 * @설명 : 증권사 API 키 등록/조회/삭제 API
 */
package com.zemnnni.invest.domain.broker.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.broker.dto.BrokerKeyRequest;
import com.zemnnni.invest.domain.broker.dto.BrokerKeyResponse;
import com.zemnnni.invest.domain.broker.service.BrokerKeyService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.Map;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/broker-keys")
public class BrokerKeyController {

    private final BrokerKeyService brokerKeyService;

    public BrokerKeyController(BrokerKeyService brokerKeyService) {
        this.brokerKeyService = brokerKeyService;
    }

    /* 내 증권사 키 목록 */
    @GetMapping
    public ApiResponse<List<BrokerKeyResponse>> getMyKeys(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(brokerKeyService.getMyKeys(authUser.getId()));
    }

    /* 증권사 키 등록 / 갱신 */
    @PostMapping
    public ApiResponse<BrokerKeyResponse> register(@AuthenticationPrincipal final AuthUser authUser, @RequestBody BrokerKeyRequest request) {
        log.info("[BrokerKeyController] 키 등록 요청 - userId: {}, broker: {}", authUser.getId(), request.getBrokerCode());
        return ApiResponse.success(brokerKeyService.register(authUser.getId(), request));
    }

    /* 증권사 키 수정 (앱키/시크릿/계좌번호/명칭 전체 갱신) */
    @PutMapping("/{id}")
    public ApiResponse<BrokerKeyResponse> update(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id, @RequestBody BrokerKeyRequest request) {
        log.info("[BrokerKeyController] 키 수정 요청 - userId: {}, id: {}", authUser.getId(), id);
        return ApiResponse.success(brokerKeyService.update(authUser.getId(), id, request));
    }

    /* 계좌 명칭만 변경 */
    @PatchMapping("/{id}/nickname")
    public ApiResponse<BrokerKeyResponse> updateNickname(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id, @RequestBody Map<String, String> body) {
        log.info("[BrokerKeyController] 명칭 변경 요청 - userId: {}, id: {}", authUser.getId(), id);
        return ApiResponse.success(brokerKeyService.updateNickname(authUser.getId(), id, body.get("nickname")));
    }

    /* 증권사 키 삭제 */
    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@AuthenticationPrincipal final AuthUser authUser, @PathVariable String id) {
        brokerKeyService.delete(authUser.getId(), id);
        return ApiResponse.success(null);
    }

    /* 지원 증권사 목록 */
    @GetMapping("/supported-brokers")
    public ApiResponse<List<String>> supportedBrokers() {
        return ApiResponse.success(brokerKeyService.supportedBrokers());
    }
}
