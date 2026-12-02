package com.zemnnni.plan.domain.push.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.push.dto.PushSubscribeRequest;
import com.zemnnni.plan.domain.push.dto.PushUnsubscribeRequest;
import com.zemnnni.plan.domain.push.dto.VapidPublicKeyResponse;
import com.zemnnni.plan.domain.push.service.PushSenderService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import java.util.Map;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/push")
public class PushController {

    private final PushSenderService pushSenderService;

    public PushController(PushSenderService pushSenderService) {
        this.pushSenderService = pushSenderService;
    }

    @GetMapping("/public-key")
    public ApiResponse<VapidPublicKeyResponse> getPublicKey() {
        return ApiResponse.success(VapidPublicKeyResponse.builder().publicKey(pushSenderService.getPublicKey()).build());
    }

    /* 디버깅용 - 내 구독 목록(개수/endpoint) 확인 */
    @GetMapping("/subscriptions")
    public ApiResponse<List<Map<String, Object>>> listMySubscriptions(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(pushSenderService.listSubscriptions(authUser.getId()));
    }

    @PostMapping("/subscribe")
    public ApiResponse<Void> subscribe(
            @RequestBody final PushSubscribeRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        pushSenderService.subscribe(request, authUser.getId());
        return ApiResponse.success(null);
    }

    @DeleteMapping("/subscribe")
    public ApiResponse<Void> unsubscribe(
            @RequestBody final PushUnsubscribeRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        pushSenderService.unsubscribe(request.getEndpoint(), authUser.getId());
        return ApiResponse.success(null);
    }
}
