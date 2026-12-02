/**
 * @작성자 : jaemin.shin
 * @파일명 : AuthWebClientConfig
 * @작성일 : 2026-07-22
 * @설명 : myworld-auth 서비스 내부 호출용 WebClient 빈 등록 - 게이트웨이를 거치지 않고
 *         클러스터 내부 ClusterIP(myworld-auth-service)로 직접 통신한다.
 */
package com.zemnnni.plan.global.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.web.reactive.function.client.WebClient;

@Configuration
public class AuthWebClientConfig {

    @Bean("authServiceWebClient")
    public WebClient authServiceWebClient(@Value("${auth.service.url}") String baseUrl) {
        return WebClient.builder()
                .baseUrl(baseUrl)
                .build();
    }
}
