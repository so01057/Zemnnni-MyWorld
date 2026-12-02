package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.common.storage.StorageClient;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;

import java.time.Clock;
import java.time.LocalDateTime;
import java.util.List;

/**
 * [UserAppIconCleanupScheduler] ORPHANED 전환된 지 유예기간이 지난 사용자 앱 아이콘을
 * 스토리지 오브젝트와 DB row에서 함께 정리하는 배치 스케줄러.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Slf4j
public class UserAppIconCleanupScheduler {

    private static final int[] ICON_SIZES = {192, 512, 180};
    private static final int GRACE_PERIOD_DAYS = 3;

    private final UserAppIconRepository userAppIconRepository;
    private final StorageClient storageClient;
    private final Clock clock;

    public UserAppIconCleanupScheduler(UserAppIconRepository userAppIconRepository, StorageClient storageClient, Clock clock) {
        this.userAppIconRepository = userAppIconRepository;
        this.storageClient = storageClient;
        this.clock = clock;
    }

    /* 매일 새벽 3시30분 - ORPHANED 전환 후 유예기간(3일)이 지난 아이콘을 정리 */
    @Scheduled(cron = "0 30 3 * * *")
    public void cleanupOrphanedIcons() {
        LocalDateTime cutoff = LocalDateTime.now(clock).minusDays(GRACE_PERIOD_DAYS);
        List<UserAppIcon> targets = userAppIconRepository.findByStatusAndOrphanedDtBefore(IconStatus.ORPHANED.value(), cutoff);
        log.info("[UserAppIconCleanupScheduler] 정리 대상 아이콘 {}건 조회됨", targets.size());

        for (UserAppIcon icon : targets) {
            try {
                for (int size : ICON_SIZES) {
                    storageClient.delete(icon.getStoragePrefix() + "icon-" + size + ".png");
                }
                userAppIconRepository.delete(icon);
                log.info("[UserAppIconCleanupScheduler] 아이콘 정리 완료 - Id: {}", icon.getId());
            } catch (Exception e) {
                /* 개별 실패가 나머지 정리 대상 처리를 막지 않도록 격리 (StockMasterSyncService 컨벤션) */
                log.error("[UserAppIconCleanupScheduler] 아이콘 정리 실패 - Id: {}", icon.getId(), e);
            }
        }
    }
}
