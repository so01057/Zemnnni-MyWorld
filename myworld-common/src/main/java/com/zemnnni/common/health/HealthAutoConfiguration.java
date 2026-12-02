package com.zemnnni.common.health;

import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.context.annotation.Bean;

/**
 * 모든 웹 애플리케이션(Servlet/WebFlux)에서 HealthController를 자동 등록하는 AutoConfiguration.
 */
@AutoConfiguration
@ConditionalOnWebApplication
public class HealthAutoConfiguration {

    @Bean
    public HealthController healthController() {
        return new HealthController();
    }
}
