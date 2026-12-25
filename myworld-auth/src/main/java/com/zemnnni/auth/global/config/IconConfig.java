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
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;

import java.time.Clock;

@Slf4j
@Configuration
@EnableScheduling
public class IconConfig {

    /* 여기에 @ConditionalOnBean(StorageClient.class)를 걸지 않는다. StorageClient는 common의 자동 설정이 만들고
       자동 설정은 이 클래스보다 뒤에 처리되어, 조건을 볼 때는 빈이 아직 없어 배치가 조용히 빠진다(T-64).
       배치는 늘 등록하고, 저장소는 ObjectProvider로 받아 돌 때 있는지 본다 */
    @Bean
    public UserAppIconCleanupScheduler userAppIconCleanupScheduler(UserAppIconRepository userAppIconRepository,
                                                                     ObjectProvider<StorageClient> storageClientProvider,
                                                                     Clock clock) {
        log.info("[IconConfig] 아이콘 정리 배치 등록 - cron: {}, 시간대: {}, 유예: {}일, 저장소: {}",
                UserAppIconCleanupScheduler.CRON, UserAppIconCleanupScheduler.ZONE,
                UserAppIconCleanupScheduler.GRACE_PERIOD_DAYS,
                storageClientProvider.getIfAvailable() != null ? "있음" : "없음(돌 때마다 건너뜀)");
        return new UserAppIconCleanupScheduler(userAppIconRepository, storageClientProvider, clock);
    }
}
