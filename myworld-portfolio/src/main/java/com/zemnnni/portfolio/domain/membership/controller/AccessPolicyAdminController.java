package com.zemnnni.portfolio.domain.membership.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.portfolio.domain.membership.dto.AccessPolicyRequest;
import com.zemnnni.portfolio.domain.membership.dto.AccessPolicyResponse;
import com.zemnnni.portfolio.domain.membership.service.AccessPolicyService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;

/* 접근 정책 관리 API — ADMIN 전용 (/api/v1/admin/** 은 pf_access_policy 에서 ADMIN 레벨로 설정됨) */
@Slf4j
@RestController
@RequestMapping("/api/v1/admin/access-policies")
public class AccessPolicyAdminController {

    private final AccessPolicyService accessPolicyService;

    public AccessPolicyAdminController(AccessPolicyService accessPolicyService) {
        this.accessPolicyService = accessPolicyService;
    }

    @GetMapping
    public ApiResponse<List<AccessPolicyResponse>> getAll() {
        return ApiResponse.success(accessPolicyService.getAll());
    }

    @PostMapping
    public ApiResponse<AccessPolicyResponse> create(@RequestBody AccessPolicyRequest request) {
        return ApiResponse.success(accessPolicyService.create(request));
    }

    @PutMapping("/{policyId}")
    public ApiResponse<AccessPolicyResponse> update(
            @PathVariable String policyId,
            @RequestBody AccessPolicyRequest request) {
        return ApiResponse.success(accessPolicyService.update(policyId, request));
    }

    @DeleteMapping("/{policyId}")
    public ApiResponse<Void> delete(@PathVariable String policyId) {
        accessPolicyService.delete(policyId);
        return ApiResponse.success(null);
    }

    /* 캐시 즉시 갱신 — 정책 변경 후 즉시 반영이 필요할 때 */
    @PostMapping("/refresh")
    public ApiResponse<Void> refreshCache() {
        accessPolicyService.refreshCache();
        return ApiResponse.success(null);
    }
}
