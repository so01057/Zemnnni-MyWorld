/**
 * @작성자 : jaemin.shin
 * @파일명 : PortalServiceController
 * @작성일 : 2026-06-29
 * @설명 : 포털 서비스 디렉터리 CRUD
 *         GET  /api/v1/portal/services         — 공개, 보이는 서비스만 (포털 홈에서 사용)
 *         GET  /api/v1/portal/services/all     — ADMIN 전용, 숨긴 서비스까지 전체 (관리 화면)
 *         POST/PUT/DELETE                      — ADMIN 전용
 */
package com.zemnnni.auth.domain.portal.controller;

import com.zemnnni.auth.domain.portal.dto.PortalServiceRequest;
import com.zemnnni.auth.domain.portal.dto.PortalServiceResponse;
import com.zemnnni.auth.domain.portal.service.PortalServiceService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

import java.util.List;

@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/portal/services")
public class PortalServiceController {

    private final PortalServiceService portalServiceService;

    public PortalServiceController(PortalServiceService portalServiceService) {
        this.portalServiceService = portalServiceService;
    }

    /* ── 공개: 포털 홈에서 보여줄 서비스 목록 ── */
    /* 게이트웨이 화이트리스트 경로다. 로그인 없이 부르므로 늘 보이는 서비스만 준다.
       옛 화면이 붙이는 all 쿼리는 받지 않고 무시한다(400이 아니라 보이는 목록) */
    @PreAuthorize("permitAll()")
    @GetMapping
    public ApiResponse<List<PortalServiceResponse>> list() {
        return ApiResponse.success(portalServiceService.getVisibleServices());
    }

    /* ── ADMIN: 숨긴 서비스까지 전체 목록 ── */
    @GetMapping("/all")
    public ApiResponse<List<PortalServiceResponse>> listAll(@AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        return ApiResponse.success(portalServiceService.getAllServices());
    }

    /* ── ADMIN: 서비스 등록 ── */
    @PostMapping
    public ApiResponse<PortalServiceResponse> create(@RequestBody final PortalServiceRequest request,
                                                     @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        return ApiResponse.success(portalServiceService.create(request));
    }

    /* ── ADMIN: 서비스 수정 ── */
    @PutMapping("/{id}")
    public ApiResponse<PortalServiceResponse> update(@PathVariable final String id, @AuthenticationPrincipal final AuthUser authUser,
                                                     @RequestBody final PortalServiceRequest request) {
        requireAdmin(authUser);
        return ApiResponse.success(portalServiceService.update(id, request));
    }

    /* ── ADMIN: 서비스 삭제 ── */
    @DeleteMapping("/{id}")
    public ApiResponse<Void> delete(@PathVariable final String id, @AuthenticationPrincipal final AuthUser authUser) {
        requireAdmin(authUser);
        portalServiceService.delete(id);
        return ApiResponse.success(null);
    }

    private void requireAdmin(final AuthUser authUser) {
        if (!authUser.isAdmin()) {
            throw new ZemnnniException(AuthErrorCode.ADMIN_REQUIRED);
        }
    }
}
