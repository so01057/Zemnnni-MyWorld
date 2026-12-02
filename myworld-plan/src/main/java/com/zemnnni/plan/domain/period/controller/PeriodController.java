package com.zemnnni.plan.domain.period.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.period.dto.PeriodDayResponse;
import com.zemnnni.plan.domain.period.dto.PeriodMarkerCreateRequest;
import com.zemnnni.plan.domain.period.dto.PeriodMarkerResponse;
import com.zemnnni.plan.domain.period.dto.SharedPeriodResponse;
import com.zemnnni.plan.domain.period.service.PeriodService;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.*;

import java.time.LocalDate;
import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/* 개인 생리 주기 기록 - 캘린더 공유 대상이 아닌 사용자 개인 데이터, 로그인 필요(default-level: AUTHENTICATED) */
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/period")
public class PeriodController {

    private final PeriodService periodService;

    public PeriodController(PeriodService periodService) {
        this.periodService = periodService;
    }

    @GetMapping("/markers")
    public ApiResponse<List<PeriodMarkerResponse>> getMarkers(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodService.getMarkers(authUser.getId()));
    }

    @PostMapping("/markers")
    public ApiResponse<PeriodMarkerResponse> createMarker(
            @RequestBody final PeriodMarkerCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodService.createMarker(request, authUser.getId()));
    }

    @PutMapping("/markers/{id}")
    public ApiResponse<PeriodMarkerResponse> updateMarker(
            @PathVariable("id") final String id,
            @RequestBody final PeriodMarkerCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodService.updateMarker(id, request, authUser.getId()));
    }

    @DeleteMapping("/markers/{id}")
    public ApiResponse<Void> deleteMarker(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        periodService.deleteMarker(id, authUser.getId());
        return ApiResponse.success(null);
    }

    @GetMapping("/predictions")
    public ApiResponse<List<PeriodDayResponse>> getPredictions(
            @RequestParam("from") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate from,
            @RequestParam("to") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate to,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodService.getPredictions(authUser.getId(), from, to));
    }

    /* 캘린더 지정 없이 내가 속한 모든 캘린더를 통틀어 공유된 생리 기간을 userId 기준으로 병합해 반환 */
    @GetMapping("/shared")
    public ApiResponse<List<SharedPeriodResponse>> getSharedPeriods(
            @RequestParam("from") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate from,
            @RequestParam("to") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate to,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(periodService.getSharedPeriods(authUser.getId(), from, to));
    }
}
