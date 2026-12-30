/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyResponse
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 목록의 한 줄(T-159a). 원문과 해시는 싣지 않는다
 */
package com.zemnnni.auth.domain.apikey.dto;

import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import lombok.AllArgsConstructor;
import lombok.Getter;

import java.time.LocalDateTime;
import java.util.List;

@Getter
@AllArgsConstructor
public class ApiKeyResponse {

    private final String id;
    private final String name;
    private final String keyPrefix;
    private final List<String> scopes;
    private final LocalDateTime createDt;
    private final LocalDateTime lastUsedDt; /* 쓴 적이 없으면 null */

    public static ApiKeyResponse of(final ApiKey apiKey) {
        return new ApiKeyResponse(apiKey.getId(), apiKey.getName(), apiKey.getKeyPrefix(), apiKey.scopeList(),
                apiKey.getCreateDt(), apiKey.getLastUsedDt());
    }
}
