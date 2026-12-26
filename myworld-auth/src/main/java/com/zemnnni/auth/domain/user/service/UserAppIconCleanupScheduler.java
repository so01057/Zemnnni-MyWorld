package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.user.constants.IconStatus;
import com.zemnnni.auth.domain.user.entity.UserAppIcon;
import com.zemnnni.auth.domain.user.repository.UserAppIconRepository;
import com.zemnnni.common.storage.StorageClient;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.dao.DataAccessException;
import org.springframework.data.domain.PageRequest;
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

    public static final String CRON = "0 30 3 * * *";
    /* 컨테이너 시간대(운영은 UTC)와 상관없이 한국 시각 새벽에 돌게 cron 시간대를 고정한다 */
    public static final String ZONE = "Asia/Seoul";
    public static final int GRACE_PERIOD_DAYS = 3;

    /* 예약 작업은 스레드 하나를 나눠 쓴다. 아이콘이 많이 쌓였거나 저장소가 멈췄을 때 이 배치가 다른 예약 작업을
       오래 막지 않게 한 회차의 양을 묶는다. 남은 것은 다음 날 이어서 지운다 */
    public static final int MAX_ICONS_PER_RUN = 500;
    public static final int MAX_CONSECUTIVE_FILE_FAILURES = 5;

    private static final int[] ICON_SIZES = {192, 512, 180};

    private final UserAppIconRepository userAppIconRepository;
    private final ObjectProvider<StorageClient> storageClientProvider;
    private final Clock clock;

    public UserAppIconCleanupScheduler(UserAppIconRepository userAppIconRepository,
                                       ObjectProvider<StorageClient> storageClientProvider, Clock clock) {
        this.userAppIconRepository = userAppIconRepository;
        this.storageClientProvider = storageClientProvider;
        this.clock = clock;
    }

    /* 매일 한국 시각 새벽 3시30분 - ORPHANED 전환 후 유예기간(3일)이 지난 아이콘을 오래된 것부터 최대 500건 정리.
       유예 기준 시각(cutoff)은 orphanedDt를 적을 때와 같은 JVM 기본 시간대로 계산한다 */
    @Scheduled(cron = CRON, zone = ZONE)
    public void cleanupOrphanedIcons() {
        StorageClient storageClient = storageClientProvider.getIfAvailable();
        if (storageClient == null) {
            log.info("[UserAppIconCleanupScheduler] 아이콘 정리 배치 건너뜀 - 저장소 설정 없음");
            return;
        }

        LocalDateTime cutoff = LocalDateTime.now(clock).minusDays(GRACE_PERIOD_DAYS);
        /* 상한보다 하나 더 읽어, 수를 세는 조회 없이 상한에 걸려 남는 것이 있는지 안다 */
        List<UserAppIcon> found = userAppIconRepository.findCleanupTargets(IconStatus.ORPHANED.value(), cutoff,
                PageRequest.of(0, MAX_ICONS_PER_RUN + 1));
        boolean overLimit = found.size() > MAX_ICONS_PER_RUN;
        List<UserAppIcon> targets = overLimit ? found.subList(0, MAX_ICONS_PER_RUN) : found;

        int deleted = 0;
        int failed = 0;
        int consecutiveFileFailures = 0;
        for (UserAppIcon icon : targets) {
            CleanupResult result = cleanupOne(storageClient, icon);
            if (result == CleanupResult.DELETED) {
                deleted++;
            } else {
                failed++;
            }
            consecutiveFileFailures = result == CleanupResult.FILE_FAILED ? consecutiveFileFailures + 1 : 0;
            if (consecutiveFileFailures == MAX_CONSECUTIVE_FILE_FAILURES) {
                break;
            }
        }
        boolean stopped = consecutiveFileFailures == MAX_CONSECUTIVE_FILE_FAILURES;
        log.info("[UserAppIconCleanupScheduler] 아이콘 정리 배치 끝 - 대상: {}건, 지움: {}건, 실패: {}건, 상한에 걸려 남음: {}, 연달아 실패해 멈춤: {}",
                targets.size(), deleted, failed, overLimit ? "예" : "아니오", stopped ? "예" : "아니오");
    }

    /* 아이콘 하나의 파일과 줄을 지운다. 하나가 실패해도 나머지는 계속 처리한다(파일 삭제가 연달아 실패할 때만 멈춘다).
       로그에는 아이콘 id와 예외 종류만 남긴다. 예외 메시지와 스택에는 객체 이름(사용자 ID 포함)이 들어갈 수 있다 */
    private CleanupResult cleanupOne(final StorageClient storageClient, final UserAppIcon icon) {
        try {
            /* StorageClient.delete는 객체가 이미 없으면 예외 없이 지나간다. 여기서 나는 예외는 저장소에 닿지 못했거나
               저장소가 거절한 경우라, 줄을 남겨 다음 날 다시 한다(줄을 지우면 파일을 찾을 길이 없어진다) */
            for (int size : ICON_SIZES) {
                storageClient.delete(icon.getStoragePrefix() + "icon-" + size + ".png");
            }
        } catch (RuntimeException e) {
            log.error("[UserAppIconCleanupScheduler] 아이콘 파일 삭제 실패, 줄을 남기고 다음 배치에서 다시 함 - Id: {}, 원인: {}",
                    icon.getId(), e.getClass().getSimpleName());
            return CleanupResult.FILE_FAILED;
        }

        try {
            userAppIconRepository.delete(icon);
        } catch (DataAccessException e) {
            log.error("[UserAppIconCleanupScheduler] 아이콘 줄 삭제 실패 - Id: {}, 원인: {}",
                    icon.getId(), e.getClass().getSimpleName());
            return CleanupResult.ROW_FAILED;
        }
        log.info("[UserAppIconCleanupScheduler] 아이콘 정리 완료 - Id: {}", icon.getId());
        return CleanupResult.DELETED;
    }

    /* 줄 삭제 실패(ROW_FAILED)는 파일이 지워진 뒤라 저장소가 멈춘 신호로 세지 않는다 */
    private enum CleanupResult {
        DELETED, FILE_FAILED, ROW_FAILED
    }
}
