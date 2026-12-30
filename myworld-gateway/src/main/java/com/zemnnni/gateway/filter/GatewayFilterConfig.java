package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.LoggerContext;
import ch.qos.logback.classic.turbo.TurboFilter;
import org.slf4j.LoggerFactory;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.MessageSource;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.context.support.AbstractResourceBasedMessageSource;
import org.springframework.data.redis.core.ReactiveStringRedisTemplate;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayFilterConfig
 * @작성일 : 2026-12-26
 * @설명 : 필터가 쓰는 설정 값, 게이트웨이 문구(gateway-messages), 로그 가리기(프레임워크 줄, 개인 API 키)를 잇는다.
 */
@Configuration
@EnableConfigurationProperties({AuthRateLimitProperties.class, ApiKeyRateLimitProperties.class})
class GatewayFilterConfig {

    GatewayFilterConfig(final MessageSource messageSource) {
        if (messageSource instanceof AbstractResourceBasedMessageSource resourceMessages) {
            resourceMessages.addBasenames("gateway-messages");
        }
        LoggerContext logs = (LoggerContext) LoggerFactory.getILoggerFactory();
        addOnce(logs, new FrameworkLogRedactor());
        addOnce(logs, new ApiKeyLogMask());
    }

    private static void addOnce(final LoggerContext logs, final TurboFilter filter) {
        if (logs.getTurboFilterList().stream().noneMatch(filter.getClass()::isInstance)) {
            filter.start();
            logs.addTurboFilter(filter);
        }
    }

    @Bean
    PublicAuthRateLimitFilter publicAuthRateLimitFilter(final AuthRateLimitProperties limits, final GatewayProblemWriter problemWriter) {
        return new PublicAuthRateLimitFilter(limits, problemWriter, System::nanoTime);
    }

    @Bean
    RedisValueLookup redisValueLookup(final ReactiveStringRedisTemplate redis) {
        return new RedisValueLookup(redis);
    }

    @Bean
    ApiKeyAuthenticator apiKeyAuthenticator(final RedisValueLookup lookup, final ReactiveStringRedisTemplate redis,
                                            final ApiKeyRateLimitProperties limits) {
        return new ApiKeyAuthenticator(lookup, redis, limits, System::nanoTime);
    }
}
