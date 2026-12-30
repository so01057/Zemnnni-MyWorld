/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCleanupScheduler
 * @작성일 : 2026-12-30
 * @설명 : 끊은 지 오래된 개인 API 키의 행을 매일 지운다(T-159e). 살아 있는 키는 고르지 않는다.
 *         auth가 둘이어도 서로 잠근 행을 건너뛰므로 같은 행을 두고 기다리지 않는다.
 */
package com.zemnnni.auth.domain.apikey.service;

import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

import java.time.Clock;
import java.time.LocalDateTime;
import java.util.List;

@Slf4j
@Component
public class ApiKeyCleanupScheduler {

    /* 리프레시 토큰 정리(04:20) 뒤에 둔다. 예약 작업은 스레드 하나를 나눠 쓴다 */
    static final String CRON = "0 40 4 * * *";
    static final String ZONE = "Asia/Seoul";
    static final int KEEP_DAYS_AFTER_REVOKE = 30;
    static final int BATCH_SIZE = 1_000;
    /* 남은 것은 다음 날 이어서 지운다 */
    static final int MAX_BATCHES_PER_RUN = 100;

    private final ApiKeyRepository apiKeyRepository;
    private final TransactionTemplate transactionTemplate;
    private final Clock clock;

    public ApiKeyCleanupScheduler(final ApiKeyRepository apiKeyRepository, final PlatformTransactionManager transactionManager,
                                  final Clock clock) {
        this.apiKeyRepository = apiKeyRepository;
        this.transactionTemplate = new TransactionTemplate(transactionManager);
        this.clock = clock;
    }

    /* 묶음마다 트랜잭션을 나눈다. 묶음 하나가 실패하면 그 회차를 끝내고, 앞서 지운 묶음은 그대로 둔다 */
    @Scheduled(cron = CRON, zone = ZONE)
    public void deleteOldRevokedKeys() {
        final LocalDateTime revokedBefore = LocalDateTime.now(clock).minusDays(KEEP_DAYS_AFTER_REVOKE);
        int deleted = 0;
        try {
            int batch = BATCH_SIZE;
            for (int i = 0; i < MAX_BATCHES_PER_RUN && batch == BATCH_SIZE; i++) {
                batch = deleteBatch(revokedBefore);
                deleted += batch;
            }
        } catch (RuntimeException e) {
            log.error("[ApiKeyCleanupScheduler] 끊은 API 키 정리 실패, 다음 날 다시 함 - 지움: {}건, 원인: {}",
                    deleted, e.getClass().getSimpleName());
            return;
        }
        log.info("[ApiKeyCleanupScheduler] 끊은 API 키 정리 끝 - 지움: {}건", deleted);
    }

    private int deleteBatch(final LocalDateTime revokedBefore) {
        final Integer count = transactionTemplate.execute(status -> {
            final List<String> ids = apiKeyRepository.lockIdsRevokedBefore(revokedBefore, BATCH_SIZE);
            return ids.isEmpty() ? 0 : apiKeyRepository.deleteByIds(ids);
        });
        return count == null ? 0 : count;
    }
}
