/**
 * @작성자 : jaemin.shin
 * @파일명 : ServiceMemberController
 * @작성일 : 2026-06-15
 * @설명 : 투자 서비스 정회원 가입/탈퇴 API
 */
package com.zemnnni.invest.domain.membership.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.invest.domain.membership.service.ServiceMemberService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/* 투자 서비스 정회원 가입/탈퇴 API (AUTHENTICATED 레벨 — 통합회원이면 가능) */
@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/invest/membership")
public class ServiceMemberController {

    private final ServiceMemberService serviceMemberService;

    public ServiceMemberController(ServiceMemberService serviceMemberService) {
        this.serviceMemberService = serviceMemberService;
    }

    /* 정회원 가입 */
    @PostMapping("/join")
    public ApiResponse<Void> join(@AuthenticationPrincipal final AuthUser authUser) {
        log.info("[ServiceMemberController] 서비스 정회원 가입 요청 - userId: {}", authUser.getId());
        serviceMemberService.join(authUser.getId());
        return ApiResponse.success(null);
    }

    /* 서비스 탈퇴 */
    @DeleteMapping("/withdraw")
    public ApiResponse<Void> withdraw(@AuthenticationPrincipal final AuthUser authUser) {
        log.info("[ServiceMemberController] 서비스 탈퇴 요청 - userId: {}", authUser.getId());
        serviceMemberService.withdraw(authUser.getId());
        return ApiResponse.success(null);
    }

    /* 내 정회원 여부 조회 */
    @GetMapping("/status")
    public ApiResponse<Boolean> getMemberStatus(@AuthenticationPrincipal final AuthUser authUser) {
        boolean isMember = serviceMemberService.isMember(authUser.getId());
        return ApiResponse.success(isMember);
    }
}
