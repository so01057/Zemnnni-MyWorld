/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyScopeResponse
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키를 만들 때 고를 수 있는 일(T-159a)
 */
package com.zemnnni.auth.domain.apikey.dto;

import com.zemnnni.auth.domain.apikey.ApiKeyScope;
import lombok.AllArgsConstructor;
import lombok.Getter;

@Getter
@AllArgsConstructor
public class ApiKeyScopeResponse {

    private final String scope;
    private final String description;

    public static ApiKeyScopeResponse of(final ApiKeyScope scope) {
        return new ApiKeyScopeResponse(scope.value(), scope.description());
    }
}
