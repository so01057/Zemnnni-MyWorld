package com.zemnnni.auth.domain.user.controller;

import com.zemnnni.common.response.PageResponse;
import com.zemnnni.auth.domain.user.dto.UserSummaryResponse;
import com.zemnnni.auth.domain.user.dto.UserCreateRequest;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.service.UserService;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users")
public class UserController {

    private final UserService userService;
    private final UserWithdrawalService userWithdrawalService;

    public UserController(UserService userService, UserWithdrawalService userWithdrawalService) {
        this.userService = userService;
        this.userWithdrawalService = userWithdrawalService;
    }

    /* 관리자: 회원 목록(페이지 단위, page는 0부터). keyword로 로그인 ID·닉네임 검색 */
    @GetMapping
    public ApiResponse<PageResponse<UserDetailResponse>> findUsers(
            @RequestParam(value = "page", defaultValue = "0") final int page,
            @RequestParam(value = "size", defaultValue = "20") final int size,
            @RequestParam(value = "keyword", required = false) final String keyword,
            @AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin()) {
            throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        }
        return ApiResponse.success(userService.findUsers(page, size, keyword));
    }

    /* 관리자: 계정 수 집계(전체·활성·관리자) */
    @GetMapping("/summary")
    public ApiResponse<UserSummaryResponse> getSummary(@AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin()) {
            throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        }
        return ApiResponse.success(userService.getSummary());
    }

    /* 공개: 가입 전 로그인 ID 중복 확인(게이트웨이 화이트리스트) */
    @PreAuthorize("permitAll()")
    @GetMapping("/check-exists")
    public ApiResponse<Boolean> checkLoginIdExists(@RequestParam("loginId") final String loginId) {
        return ApiResponse.success(userService.checkLoginIdExists(loginId));
    }

    @GetMapping("/{id}")
    public ApiResponse<UserDetailResponse> findUser(@PathVariable("id") final String id,
                                                    @AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin() && !id.equals(authUser.getId())) {
            throw new ZemnnniException(AuthErrorCode.OWN_ACCOUNT_ONLY);
        }
        return ApiResponse.success(userService.findUserById(id));
    }

    /**
     * 닉네임만 노출하는 경량 엔드포인트 - 이메일/로그인ID 등 민감 정보는 포함하지 않으므로
     * 본인/관리자 제한 없이 다른 서비스(plan의 캘린더 멤버 표시명 등)에서 자유롭게 조회 가능.
     */
    /* 공개: plan 서비스가 사용자 헤더 없이 내부 호출(AuthUserClient) */
    @PreAuthorize("permitAll()")
    @GetMapping("/{id}/nickname")
    public ApiResponse<String> findNickname(@PathVariable("id") final String id) {
        return ApiResponse.success(userService.findNicknameById(id));
    }

    /* 공개: 회원 가입(게이트웨이 화이트리스트) */
    @PreAuthorize("permitAll()")
    @PostMapping
    public ApiResponse<UserDetailResponse> registerUser(@RequestBody final UserCreateRequest request) {
        UserDetailResponse response = userService.registerUser(
                request.getLoginId(), request.getPassword(), request.getNickname());
        return ApiResponse.success(response);
    }

    @PatchMapping("/{id}/role")
    public ApiResponse<UserDetailResponse> changeRole(@PathVariable("id") final String id,
                                                      @RequestParam("role") final String role,
                                                      @AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin()) throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        return ApiResponse.success(userService.changeRole(id, role, authUser.getId()));
    }

    @PatchMapping("/{id}/toggle-status")
    public ApiResponse<UserDetailResponse> toggleStatus(@PathVariable("id") final String id,
                                                        @AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin()) throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        return ApiResponse.success(userService.toggleStatus(id, authUser.getId()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> deleteUser(@PathVariable("id") final String id, @AuthenticationPrincipal final AuthUser authUser) {
        if (!authUser.isAdmin()) throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        userWithdrawalService.withdrawByAdmin(id, authUser.getId());
        return ApiResponse.success(null);
    }
}
