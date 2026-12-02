/**
 * @작성자 : jaemin.shin
 * @파일명 : WebClientConfig
 * @작성일 : 2026-06-15
 * @설명 : 브로커 외부 API 호출용 WebClient 빈 등록
 */
package com.zemnnni.invest.global.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.web.reactive.function.client.WebClient;

@Configuration
public class WebClientConfig {

    @Bean("tossWebClient")
    public WebClient tossWebClient(@Value("${invest.broker.toss.base-url}") String baseUrl) {
        return WebClient.builder()
                .baseUrl(baseUrl)
                .defaultHeader("Content-Type", "application/json")
                .build();
    }

    @Bean("kisWebClient")
    public WebClient kisWebClient(@Value("${invest.broker.kis.base-url}") String baseUrl) {
        return WebClient.builder()
                .baseUrl(baseUrl)
                .defaultHeader("Content-Type", "application/json")
                .build();
    }

    @Bean("kiwoomWebClient")
    public WebClient kiwoomWebClient(@Value("${invest.broker.kiwoom.base-url}") String baseUrl) {
        return WebClient.builder()
                .baseUrl(baseUrl)
                .defaultHeader("Content-Type", "application/json;charset=UTF-8")
                .build();
    }
}
