/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenCleanupScheduler
 * @작성일 : 2026-12-27
 * @설명 : 만료된 지 오래된 리프레시 토큰과 탈퇴한 사용자의 리프레시 토큰을 매일 지운다(T-135).
 *         만료 전의 토큰은 끊겼거나 버린 것이라도 지우지 않는다. 다시 들어왔을 때 알아보는 데 필요하다(RefreshTokenService).
 */
package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.repository.RefreshTokenRepository;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

import java.time.Clock;
import java.time.Duration;
import java.time.LocalDateTime;
import java.util.List;
import java.util.function.IntUnaryOperator;

@Slf4j
@Component
public class RefreshTokenCleanupScheduler {

    static final String CRON = "0 20 4 * * *";
    /* 컨테이너 시간대(운영은 UTC)와 상관없이 한국 시각 새벽에 돌게 cron 시간대를 고정한다 */
    static final String ZONE = "Asia/Seoul";
    /* 서버의 시계 차이와 문제를 되짚어 볼 때를 위해 만료 뒤에도 남겨 두는 기간 */
    static final int KEEP_DAYS_AFTER_EXPIRY = 7;
    static final int BATCH_SIZE = 1_000;
    /* 예약 작업은 스레드 하나를 나눠 쓴다. 남은 것은 다음 날 이어서 지운다 */
    static final int MAX_ROWS_PER_RUN = 100_000;

    private final RefreshTokenRepository refreshTokenRepository;
    private final TransactionTemplate transactionTemplate;
    private final Clock clock;

    public RefreshTokenCleanupScheduler(final RefreshTokenRepository refreshTokenRepository,
                                        final PlatformTransactionManager transactionManager, final Clock clock) {
        this.refreshTokenRepository = refreshTokenRepository;
        this.transactionTemplate = new TransactionTemplate(transactionManager);
        this.clock = clock;
    }

    /* 묶음마다 트랜잭션을 나눈다. 묶음 하나가 실패하면 그 회차를 끝내고, 앞서 지운 묶음은 그대로 둔다 */
    @Scheduled(cron = CRON, zone = ZONE)
    public void deleteOldTokens() {
        final long startedAt = System.nanoTime();
        final LocalDateTime expiredBefore = LocalDateTime.now(clock).minusDays(KEEP_DAYS_AFTER_EXPIRY);
        final List<IntUnaryOperator> steps = List.of(this::deleteOfWithdrawnUsers, limit -> deleteExpired(expiredBefore, limit));
        int deleted = 0;
        try {
            for (IntUnaryOperator step : steps) {
                int limit;
                int batch;
                do {
                    limit = Math.min(BATCH_SIZE, MAX_ROWS_PER_RUN - deleted);
                    batch = limit == 0 ? 0 : inTransaction(step, limit);
                    deleted += batch;
                } while (batch > 0 && batch == limit);
            }
        } catch (RuntimeException e) {
            log.error("[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 실패, 다음 날 다시 함 - 지움: {}건, 걸린 시간: {}ms, 원인: {}",
                    deleted, elapsedMs(startedAt), e.getClass().getSimpleName());
            return;
        }
        log.info("[RefreshTokenCleanupScheduler] 리프레시 토큰 정리 끝 - 지움: {}건, 걸린 시간: {}ms", deleted, elapsedMs(startedAt));
    }

    private int inTransaction(final IntUnaryOperator step, final int limit) {
        final Integer count = transactionTemplate.execute(status -> step.applyAsInt(limit));
        return count == null ? 0 : count;
    }

    /* 갱신, 전체 끊기, 탈퇴와 같이 사용자 행을 먼저 잠근다. 상태는 탈퇴 트랜잭션이 커밋되어야 바뀌므로 진행 중인 탈퇴는 고르지 않는다 */
    private int deleteOfWithdrawnUsers(final int limit) {
        final List<String> userIds = refreshTokenRepository.lockUserIdsWithTokensByStatus(UserWithdrawalService.STATUS_DELETED, limit);
        return userIds.isEmpty() ? 0 : delete(refreshTokenRepository.lockIdsByUserIds(userIds, limit));
    }

    private int deleteExpired(final LocalDateTime expiredBefore, final int limit) {
        return delete(refreshTokenRepository.lockIdsExpiredBefore(expiredBefore, limit));
    }

    private int delete(final List<String> ids) {
        return ids.isEmpty() ? 0 : refreshTokenRepository.deleteByIds(ids);
    }

    private static long elapsedMs(final long startedAt) {
        return Duration.ofNanos(System.nanoTime() - startedAt).toMillis();
    }
}
