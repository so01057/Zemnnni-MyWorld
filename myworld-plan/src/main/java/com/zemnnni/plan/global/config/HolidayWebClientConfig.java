/**
 * @작성자 : jaemin.shin
 * @파일명 : HolidayWebClientConfig
 * @작성일 : 2026-07-20
 * @설명 : 공공데이터포탈(한국천문연구원 특일 정보) 외부 API 호출용 WebClient 빈 등록
 */
package com.zemnnni.plan.global.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.web.reactive.function.client.WebClient;

@Configuration
public class HolidayWebClientConfig {

    @Bean("dataGoKrWebClient")
    public WebClient dataGoKrWebClient(@Value("${datagokr.special-day.base-url}") String baseUrl) {
        return WebClient.builder()
                .baseUrl(baseUrl)
                .build();
    }
}
