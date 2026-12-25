package com.zemnnni.auth.global.config;

import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.auth.domain.user.service.UserAppIconCleanupScheduler;
import com.zemnnni.common.storage.LocalDiskStorageAutoConfiguration;
import com.zemnnni.common.storage.LocalDiskStorageClient;
import com.zemnnni.common.storage.S3StorageClient;
import com.zemnnni.common.storage.StorageAutoConfiguration;
import com.zemnnni.common.storage.StorageClient;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.nio.file.Path;
import java.time.Clock;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verifyNoInteractions;

/**
 * @작성자 : zemnnni
 * @파일명 : IconConfigRegistrationTest
 * @작성일 : 2026-12-24
 * @설명 : 운영처럼 저장소 설정이 있을 때 아이콘 정리 배치 빈이 실제로 등록되는지 검증 (T-64).
 *        IconConfig는 서비스가 선언한 설정이고 StorageClient는 common의 자동 설정이 만든다.
 *        자동 설정은 서비스 설정보다 뒤에 처리되므로, 서비스 설정에 @ConditionalOnBean(StorageClient.class)를 걸면
 *        조건을 볼 때 StorageClient가 아직 없어 배치 빈이 조용히 빠진다. 이 테스트는 그 순서 그대로 컨텍스트를 띄운다.
 */
class IconConfigRegistrationTest {

    private final ApplicationContextRunner runner = new ApplicationContextRunner()
            .withConfiguration(AutoConfigurations.of(StorageAutoConfiguration.class, LocalDiskStorageAutoConfiguration.class))
            .withUserConfiguration(IconConfig.class, Collaborators.class);

    @Test
    @DisplayName("S3 호환 저장소 설정이 있으면 정리 배치 빈이 등록된다")
    void registersSchedulerWithObjectStorage() {
        runner.withPropertyValues(
                        "myworld.storage.endpoint=http://storage.test.invalid:9000",
                        "myworld.storage.access-key=test-access",
                        "myworld.storage.secret-key=test-secret-value",
                        "myworld.storage.bucket=test-bucket",
                        "myworld.storage.public-base-url=http://storage.test.invalid/test-bucket")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    assertThat(context.getBean(StorageClient.class)).isInstanceOf(S3StorageClient.class);
                    assertThat(context).hasSingleBean(UserAppIconCleanupScheduler.class);
                });
    }

    @Test
    @DisplayName("로컬 디스크 저장소 설정만 있어도 정리 배치 빈이 등록된다")
    void registersSchedulerWithLocalDisk(@TempDir Path dir) {
        runner.withPropertyValues(
                        "myworld.storage.endpoint=",
                        "myworld.storage.local-dir=" + dir.toString().replace('\\', '/'),
                        "myworld.storage.public-base-url=http://storage.test.invalid/icons")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    assertThat(context.getBean(StorageClient.class)).isInstanceOf(LocalDiskStorageClient.class);
                    assertThat(context).hasSingleBean(UserAppIconCleanupScheduler.class);
                });
    }

    @Test
    @DisplayName("저장소 설정이 없으면 배치는 떠도 아무것도 조회하지 않고 끝난다")
    void skipsRunWithoutStorage() {
        runner.withPropertyValues("myworld.storage.endpoint=", "myworld.storage.local-dir=")
                .run(context -> {
                    assertThat(context).hasNotFailed();
                    assertThat(context).doesNotHaveBean(StorageClient.class);

                    context.getBean(UserAppIconCleanupScheduler.class).cleanupOrphanedIcons();

                    verifyNoInteractions(context.getBean(UserAppIconRepository.class));
                });
    }

    @Configuration
    static class Collaborators {
        @Bean
        UserAppIconRepository userAppIconRepository() {
            return mock(UserAppIconRepository.class);
        }

        @Bean
        Clock clock() {
            return Clock.systemDefaultZone();
        }
    }
}
