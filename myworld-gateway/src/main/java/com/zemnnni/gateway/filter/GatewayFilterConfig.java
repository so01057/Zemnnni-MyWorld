package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.LoggerContext;
import org.slf4j.LoggerFactory;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.MessageSource;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.support.AbstractResourceBasedMessageSource;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayFilterConfig
 * @작성일 : 2026-12-26
 * @설명 : 필터가 쓰는 설정 값, 게이트웨이 문구(gateway-messages), 프레임워크 로그 가리기를 잇는다.
 */
@Configuration
@EnableConfigurationProperties(AuthRateLimitProperties.class)
class GatewayFilterConfig {

    GatewayFilterConfig(final MessageSource messageSource) {
        if (messageSource instanceof AbstractResourceBasedMessageSource resourceMessages) {
            resourceMessages.addBasenames("gateway-messages");
        }
        LoggerContext logs = (LoggerContext) LoggerFactory.getILoggerFactory();
        if (logs.getTurboFilterList().stream().noneMatch(FrameworkLogRedactor.class::isInstance)) {
            FrameworkLogRedactor redactor = new FrameworkLogRedactor();
            redactor.start();
            logs.addTurboFilter(redactor);
        }
    }

    @Bean
    PublicAuthRateLimitFilter publicAuthRateLimitFilter(final AuthRateLimitProperties limits, final GatewayProblemWriter problemWriter) {
        return new PublicAuthRateLimitFilter(limits, problemWriter, System::nanoTime);
    }
}
