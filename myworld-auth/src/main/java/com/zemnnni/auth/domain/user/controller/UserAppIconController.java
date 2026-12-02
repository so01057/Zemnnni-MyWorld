package com.zemnnni.auth.domain.user.controller;

import com.zemnnni.auth.domain.user.dto.UserAppIconResponse;
import com.zemnnni.auth.domain.user.service.UserAppIconService;
import com.zemnnni.common.response.ApiResponse;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.MediaType;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.multipart.MultipartFile;

import java.util.Map;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

/**
 * [UserAppIconController] 사용자별 · 앱별 커스텀 PWA 아이콘 제어 REST API 노출 컨트롤러 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/users")
public class UserAppIconController {

    private final UserAppIconService userAppIconService;

    /* 수동 생성자 주입 표준 */
    public UserAppIconController(UserAppIconService userAppIconService) {
        this.userAppIconService = userAppIconService;
    }

    /**
     * 로그인된 회원 본인의 특정 앱 커스텀 아이콘을 조회합니다.
     */
    @GetMapping("/me/icon")
    public ApiResponse<UserAppIconResponse> getIcon(
            @RequestParam("app") final String appKey,
            @AuthenticationPrincipal final AuthUser authUser) {

        log.debug("[UserAppIconController] 내 앱 아이콘 조회 요청 수신 - User: {}, App: {}", authUser.getId(), appKey);

        return ApiResponse.success(userAppIconService.getIcon(authUser.getId(), appKey));
    }

    /**
     * 로그인된 회원 본인의 특정 앱 커스텀 아이콘을 업로드합니다.
     */
    @PostMapping(value = "/me/icon", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<UserAppIconResponse> uploadIcon(
            @RequestParam("app") final String appKey,
            @RequestParam("file") final MultipartFile file,
            @AuthenticationPrincipal final AuthUser authUser) {

        log.debug("[UserAppIconController] 앱 아이콘 업로드 요청 수신 - User: {}, App: {}", authUser.getId(), appKey);

        return ApiResponse.success(userAppIconService.uploadIcon(authUser.getId(), appKey, file));
    }

    /**
     * 로그인된 회원 본인의 특정 앱 커스텀 아이콘을 즉시 ORPHANED 전환합니다(오브젝트 삭제는 배치가 수행).
     */
    @DeleteMapping("/me/icon")
    public ApiResponse<Void> deleteIcon(
            @RequestParam("app") final String appKey,
            @AuthenticationPrincipal final AuthUser authUser) {

        log.debug("[UserAppIconController] 앱 아이콘 삭제 요청 수신 - User: {}, App: {}", authUser.getId(), appKey);

        userAppIconService.deleteIcon(authUser.getId(), appKey);
        return ApiResponse.success(null);
    }

    /**
     * 브라우저가 홈 화면 설치/WebAPK 백그라운드 갱신 시 인증 헤더 없이 직접 fetch하는 공개 manifest.json.
     * 게이트웨이 JwtAuthorizationFilter의 화이트리스트에 이 경로가 등록되어 있어야 정상 동작한다.
     */
    /* 공개: 브라우저가 인증 헤더 없이 가져가는 사용자별 manifest(게이트웨이 화이트리스트) */
    @PreAuthorize("permitAll()")
    @GetMapping(value = "/{userId}/icon/manifest", produces = "application/manifest+json")
    public Map<String, Object> getManifest(
            @PathVariable("userId") final String userId,
            @RequestParam("app") final String appKey) {

        return userAppIconService.getManifest(userId, appKey);
    }
}
