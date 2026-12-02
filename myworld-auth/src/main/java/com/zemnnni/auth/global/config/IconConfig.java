/**
 * @작성자 : jaemin.shin
 * @파일명 : IconConfig
 * @작성일 : 2026-07-08
 * @설명 : 사용자 앱 아이콘 정리 배치 빈 등록 (myworld-auth 최초 @EnableScheduling 도입)
 */
package com.zemnnni.auth.global.config;

import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.service.UserAppIconCleanupScheduler;
import com.zemnnni.common.storage.StorageClient;
import org.springframework.boot.autoconfigure.condition.ConditionalOnBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;

import java.time.Clock;

@Configuration
@EnableScheduling
public class IconConfig {

    /* 오브젝트 스토리지 미설정 시 정리할 대상 자체가 없으므로, StorageClient 빈이 있을 때만 등록 */
    @Bean
    @ConditionalOnBean(StorageClient.class)
    public UserAppIconCleanupScheduler userAppIconCleanupScheduler(UserAppIconRepository userAppIconRepository,
                                                                     StorageClient storageClient, Clock clock) {
        return new UserAppIconCleanupScheduler(userAppIconRepository, storageClient, clock);
    }
}
