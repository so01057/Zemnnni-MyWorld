package com.zemnnni.plan.domain.periodshare.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.periodshare.dto.PeriodShareLabelUpdateRequest;
import com.zemnnni.plan.domain.periodshare.dto.PeriodShareRedeemRequest;
import com.zemnnni.plan.domain.periodshare.dto.PeriodShareResponse;
import com.zemnnni.plan.domain.periodshare.service.PeriodShareService;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/* 생리 주기 1:1 공유 연결 - 캘린더와 무관하게 코드 하나로 딱 한 명과만 연결 */
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/period/shares")
public class PeriodShareController {

    private final PeriodShareService periodShareService;

    public PeriodShareController(PeriodShareService periodShareService) {
        this.periodShareService = periodShareService;
    }

    @GetMapping
    public ApiResponse<List<PeriodShareResponse>> getMyShares(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodShareService.getMyShares(authUser.getId()));
    }

    @PostMapping
    public ApiResponse<PeriodShareResponse> createShare(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodShareService.createShare(authUser.getId()));
    }

    @PostMapping("/redeem")
    public ApiResponse<PeriodShareResponse> redeem(
            @RequestBody final PeriodShareRedeemRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodShareService.redeem(request.getInviteCode(), authUser.getId()));
    }

    @PutMapping("/{id}/label")
    public ApiResponse<PeriodShareResponse> updateLabel(
            @PathVariable("id") final String id,
            @RequestBody final PeriodShareLabelUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodShareService.updateLabel(id, request.getLabel(), authUser.getId()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> revoke(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        periodShareService.revoke(id, authUser.getId());
        return ApiResponse.success(null);
    }
}
