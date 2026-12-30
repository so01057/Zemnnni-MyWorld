/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyScope
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키로 할 수 있는 일의 목록(T-159a). 아는 값은 여기 한 곳에만 둔다
 */
package com.zemnnni.auth.domain.apikey;

import java.util.Arrays;
import java.util.Optional;

public enum ApiKeyScope {

    NOTIFY_SEND("notify:send", "내 알림 방에 알림 보내기");

    private final String value;
    private final String description;

    ApiKeyScope(final String value, final String description) {
        this.value = value;
        this.description = description;
    }

    public String value() {
        return value;
    }

    public String description() {
        return description;
    }

    public static Optional<ApiKeyScope> find(final String value) {
        return Arrays.stream(values()).filter(scope -> scope.value.equals(value)).findFirst();
    }
}
