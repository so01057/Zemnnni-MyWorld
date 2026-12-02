package com.zemnnni.invest.domain.membership.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.membership.dto.GradeMasterRequest;
import com.zemnnni.invest.domain.membership.dto.GradeMasterResponse;
import com.zemnnni.invest.domain.membership.service.GradeMasterService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;

/* 투자 서비스 등급 마스터 관리 API — ADMIN 전용 */
@Slf4j
@RestController
@RequestMapping("/api/v1/invest/admin/grades")
public class GradeMasterAdminController {

    private final GradeMasterService gradeMasterService;

    public GradeMasterAdminController(GradeMasterService gradeMasterService) {
        this.gradeMasterService = gradeMasterService;
    }

    @GetMapping
    public ApiResponse<List<GradeMasterResponse>> getAll() {
        return ApiResponse.success(gradeMasterService.getAll());
    }

    @PostMapping
    public ApiResponse<GradeMasterResponse> create(@RequestBody GradeMasterRequest request) {
        return ApiResponse.success(gradeMasterService.create(request));
    }

    @PutMapping("/{gradeCode}")
    public ApiResponse<GradeMasterResponse> update(
            @PathVariable String gradeCode,
            @RequestBody GradeMasterRequest request) {
        return ApiResponse.success(gradeMasterService.update(gradeCode, request));
    }

    @DeleteMapping("/{gradeCode}")
    public ApiResponse<Void> delete(@PathVariable String gradeCode) {
        gradeMasterService.delete(gradeCode);
        return ApiResponse.success(null);
    }
}
