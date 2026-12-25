package com.zemnnni.auth.domain.auth.controller;

import com.zemnnni.auth.domain.auth.oauth2.OAuthProviderRegistry;
import com.zemnnni.common.response.ApiResponse;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : OAuthProviderController
 * @작성일 : 2026-12-25
 * @설명 : 로그인 화면이 어떤 소셜 로그인 버튼을 보일지 정할 수 있게, 켜진 제공자의 이름만 알려 준다.
 *         설정값(client id 등)은 주지 않는다. 로그인 전에 부르는 공개 경로다(T-84a)
 */
@RestController
public class OAuthProviderController {

    public static final String PATH = "/oauth2/providers";

    private final OAuthProviderRegistry providerRegistry;

    public OAuthProviderController(final OAuthProviderRegistry providerRegistry) {
        this.providerRegistry = providerRegistry;
    }

    @GetMapping(PATH)
    public ApiResponse<List<String>> enabledProviders() {
        return ApiResponse.success(providerRegistry.names());
    }
}
