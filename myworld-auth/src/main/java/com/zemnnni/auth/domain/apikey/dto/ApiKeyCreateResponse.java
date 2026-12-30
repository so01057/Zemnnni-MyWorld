/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreateResponse
 * @작성일 : 2026-12-30
 * @설명 : 만든 개인 API 키(T-159a). 키 원문(key)은 이 답에서만 한 번 나간다
 */
package com.zemnnni.auth.domain.apikey.dto;

import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import lombok.AllArgsConstructor;
import lombok.Getter;

import java.util.List;

@Getter
@AllArgsConstructor
public class ApiKeyCreateResponse {

    private final String id;
    private final String name;
    private final String keyPrefix;
    private final List<String> scopes;
    private final String key;

    public static ApiKeyCreateResponse of(final ApiKey apiKey, final String rawKey) {
        return new ApiKeyCreateResponse(apiKey.getId(), apiKey.getName(), apiKey.getKeyPrefix(), apiKey.scopeList(), rawKey);
    }
}
