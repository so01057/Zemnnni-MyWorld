/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyController
 * @작성일 : 2026-12-30
 * @설명 : 로그인한 사용자가 자기 계정의 개인 API 키를 만들고, 보고, 끊는 API(T-159a)
 */
package com.zemnnni.auth.domain.apikey.controller;

import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateRequest;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyScopeResponse;
import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.response.ApiResponse;
import org.springframework.http.HttpStatus;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping(ApiKeyController.PATH)
public class ApiKeyController {

    static final String PATH = "/api/v1/users/me/api-keys";

    private final ApiKeyService apiKeyService;

    public ApiKeyController(final ApiKeyService apiKeyService) {
        this.apiKeyService = apiKeyService;
    }

    @GetMapping
    public ApiResponse<List<ApiKeyResponse>> getApiKeys(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(apiKeyService.getLiveKeys(authUser.getId()));
    }

    @GetMapping("/scopes")
    public ApiResponse<List<ApiKeyScopeResponse>> getScopes() {
        return ApiResponse.success(apiKeyService.getScopes());
    }

    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    public ApiResponse<ApiKeyCreateResponse> createApiKey(@RequestBody final ApiKeyCreateRequest request,
                                                          @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(apiKeyService.create(authUser.getId(), request));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> revokeApiKey(@PathVariable("id") final String id,
                                          @AuthenticationPrincipal final AuthUser authUser) {
        apiKeyService.revoke(authUser.getId(), id);
        return ApiResponse.success(null);
    }

    /* 위에 없는 주소와 메서드. 맡지 않으면 Spring의 기본 오류가 받은 주소를 문구와 로그에 적는다 */
    @RequestMapping("/*/**")
    public ApiResponse<Void> rejectUnknownPath() {
        throw new ZemnnniException(AuthErrorCode.API_KEY_NOT_FOUND);
    }
}
