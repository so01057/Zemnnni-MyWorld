package com.zemnnni.gateway.filter;

import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.boot.context.properties.bind.DefaultValue;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRateLimitProperties
 * @작성일 : 2026-12-31
 * @설명 : 개인 API 키로 온 요청의 분당 한도. 공개 인증 경로의 한도(AuthRateLimitProperties)와 따로 센다.
 *        1보다 작은 값이면 기동하지 않는다(실수로 제한이 꺼지거나 모두 막히지 않게).
 *
 * @param perKeyPerMinute  맞는 키 하나
 * @param rejectedPerMinute 틀린 키를 보낸 클라이언트 주소 하나
 * @param maxEntries       메모리에 두는 키·주소 수의 상한
 */
@ConfigurationProperties(prefix = "myworld.gateway.api-key-rate-limit")
public record ApiKeyRateLimitProperties(@DefaultValue("60") int perKeyPerMinute,
                                        @DefaultValue("20") int rejectedPerMinute,
                                        @DefaultValue("20000") int maxEntries) {

    public ApiKeyRateLimitProperties {
        if (perKeyPerMinute < 1 || rejectedPerMinute < 1 || maxEntries < 1) {
            throw new IllegalArgumentException("myworld.gateway.api-key-rate-limit 값은 모두 1 이상이어야 한다");
        }
    }
}
