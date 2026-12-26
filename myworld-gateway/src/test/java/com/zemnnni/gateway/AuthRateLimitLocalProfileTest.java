package com.zemnnni.gateway;

import com.zemnnni.gateway.filter.AuthRateLimitProperties;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.boot.test.context.ConfigDataApplicationContextInitializer;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : AuthRateLimitLocalProfileTest
 * @작성일 : 2026-12-26
 * @설명 : 공개 인증 경로의 한도가 local 프로필에서만 올라가고, 환경 변수로 바꿀 수 있고, 꺼지지는 않는지 실제 설정 파일로 검증
 */
class AuthRateLimitLocalProfileTest {

    private final ApplicationContextRunner runner = new ApplicationContextRunner()
            .withInitializer(new ConfigDataApplicationContextInitializer())
            .withUserConfiguration(LimitsConfig.class);

    @Test
    @DisplayName("기본 프로필은 운영 기본값, local 프로필은 올린 값을 쓴다")
    void raisesLimitsOnlyInLocalProfile() {
        runner.run(context -> assertThat(context.getBean(AuthRateLimitProperties.class))
                .isEqualTo(new AuthRateLimitProperties(10, 120, 30, 120, 20000)));
        runner.withSystemProperties("spring.profiles.active=local")
                .run(context -> assertThat(context.getBean(AuthRateLimitProperties.class))
                        .isEqualTo(new AuthRateLimitProperties(300, 1200, 300, 2400, 20000)));
    }

    @Test
    @DisplayName("local 프로필의 값은 환경 변수 이름으로 바꾸고, 0은 받지 않는다")
    void localLimitsAreOverridable() {
        runner.withSystemProperties("spring.profiles.active=local", "AUTH_RATE_LIMIT_LOGIN_PER_MINUTE=10")
                .run(context -> assertThat(context.getBean(AuthRateLimitProperties.class).loginPerMinute()).isEqualTo(10));
        runner.withSystemProperties("spring.profiles.active=local", "AUTH_RATE_LIMIT_LOGIN_PER_MINUTE=0")
                .run(context -> assertThat(context).hasFailed());
    }

    @EnableConfigurationProperties(AuthRateLimitProperties.class)
    static class LimitsConfig {
    }
}
