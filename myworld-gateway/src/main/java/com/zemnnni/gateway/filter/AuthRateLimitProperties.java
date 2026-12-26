package com.zemnnni.gateway.filter;

import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.boot.context.properties.bind.DefaultValue;

/**
 * @작성자 : zemnnni
 * @파일명 : AuthRateLimitProperties
 * @작성일 : 2026-12-26
 * @설명 : 공개 인증 경로의 분당 요청 한도(클라이언트 주소와 묶음마다). 운영 값은 여기 적은 기본값이고, 로컬 프로필만 application-local.yml에서
 *        올린다. 1보다 작은 값이면 기동하지 않는다(실수로 제한이 꺼지거나 모두 막히지 않게).
 *
 * @param loginPerMinute   로그인·가입
 * @param refreshPerMinute 토큰 갱신(silent)
 * @param lookupPerMinute  소셜 대기 조회·확인·가입, 아이디 중복 확인
 * @param otherPerMinute   그 밖의 공개 auth 경로
 * @param maxEntries       메모리에 두는 주소·묶음 수의 상한
 */
@ConfigurationProperties(prefix = "myworld.gateway.auth-rate-limit")
public record AuthRateLimitProperties(@DefaultValue("10") int loginPerMinute,
                                      @DefaultValue("120") int refreshPerMinute,
                                      @DefaultValue("30") int lookupPerMinute,
                                      @DefaultValue("120") int otherPerMinute,
                                      @DefaultValue("20000") int maxEntries) {

    public AuthRateLimitProperties {
        if (loginPerMinute < 1 || refreshPerMinute < 1 || lookupPerMinute < 1 || otherPerMinute < 1 || maxEntries < 1) {
            throw new IllegalArgumentException("myworld.gateway.auth-rate-limit 값은 모두 1 이상이어야 한다");
        }
    }
}
