package com.zemnnni.portfolio.domain.portfolio.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioCreateRequest;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioDetailResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioResponse;
import com.zemnnni.portfolio.domain.portfolio.dto.PortfolioUpdateRequest;
import com.zemnnni.portfolio.domain.portfolio.service.PortfolioService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/portfolios")
public class PortfolioController {

    private final PortfolioService portfolioService;

    public PortfolioController(PortfolioService portfolioService) {
        this.portfolioService = portfolioService;
    }

    @PostMapping
    public ApiResponse<PortfolioDetailResponse> createPortfolio(
            @RequestBody final PortfolioCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {

        String userId = authUser.getId();
        log.debug("[PortfolioController] 포트폴리오 생성 - user: {}", userId);
        return ApiResponse.success(portfolioService.createPortfolio(request, userId));
    }

    @GetMapping("/{id}")
    public ApiResponse<PortfolioDetailResponse> getPortfolio(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {

        String userId   = authUser.getId();
        String userRole = authUser.getRole();
        log.debug("[PortfolioController] 포트폴리오 상세 조회 - id: {}, user: {}", id, userId);
        return ApiResponse.success(portfolioService.getPortfolio(id, userId, userRole));
    }

    @GetMapping
    public ApiResponse<List<PortfolioResponse>> getMyPortfolios(@AuthenticationPrincipal final AuthUser authUser) {
        String userId = authUser.getId();
        log.debug("[PortfolioController] 포트폴리오 목록 조회 - user: {}", userId);
        return ApiResponse.success(portfolioService.getMyPortfolios(userId));
    }

    @PutMapping("/{id}")
    public ApiResponse<PortfolioDetailResponse> updatePortfolio(
            @PathVariable("id") final String id,
            @RequestBody final PortfolioUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {

        String userId   = authUser.getId();
        String userRole = authUser.getRole();
        log.debug("[PortfolioController] 포트폴리오 수정 - id: {}, user: {}", id, userId);
        return ApiResponse.success(portfolioService.updatePortfolio(id, request, userId, userRole));
    }

    @PatchMapping("/{id}/toggle-status")
    public ApiResponse<Void> togglePortfolioStatus(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {

        String userId   = authUser.getId();
        String userRole = authUser.getRole();
        log.debug("[PortfolioController] 포트폴리오 상태 토글 - id: {}, user: {}", id, userId);
        portfolioService.togglePortfolioStatus(id, userId, userRole);
        return ApiResponse.success(null);
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> deletePortfolio(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {

        String userId   = authUser.getId();
        String userRole = authUser.getRole();
        log.debug("[PortfolioController] 포트폴리오 삭제 - id: {}, user: {}", id, userId);
        portfolioService.deletePortfolio(id, userId, userRole);
        return ApiResponse.success(null);
    }

}
