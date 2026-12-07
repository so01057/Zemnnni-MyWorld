/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalConfig
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴 이벤트 소비자 등록. 소비자 그룹 이름은 서비스 이름이라 서비스마다 따로 끝까지 읽는다 (DM-1)
 */
package com.zemnnni.portfolio.global.config;

import com.zemnnni.common.withdrawal.UserWithdrawalConsumer;
import com.zemnnni.portfolio.domain.membership.service.UserWithdrawalCleanupService;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.data.redis.core.StringRedisTemplate;

import java.time.Duration;

@Configuration
public class UserWithdrawalConfig {

    @Bean
    public UserWithdrawalConsumer userWithdrawalConsumer(StringRedisTemplate stringRedisTemplate, UserWithdrawalCleanupService cleanupService,
                                                         @Value("${myworld.withdrawal.consume-interval-ms}") long intervalMs) {
        return new UserWithdrawalConsumer(stringRedisTemplate, cleanupService, "portfolio", Duration.ofMillis(intervalMs));
    }
}
