/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeySyncScheduler
 * @작성일 : 2026-12-30
 * @설명 : auth가 뜰 때와 그 뒤 5분마다 살아 있는 개인 API 키 전부를 Redis에 다시 쓴다(T-159a).
 *         Redis가 비워져도 다음 주기에 돌아오고, auth가 TTL(15분)보다 오래 멈추면 키는 통하지 않는다.
 *         같은 주기에 보내지 못한 알림(키가 만들어짐)도 다시 보낸다(T-159g).
 */
package com.zemnnni.auth.domain.apikey.service;

import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.util.List;

@Slf4j
@Component
public class ApiKeySyncScheduler {

    static final long INTERVAL_MS = 5 * 60 * 1000L;
    /* 예약 작업은 스레드 하나를 나눠 쓴다. Redis가 답하지 않으면 사용자마다 기다리지 않고 그 회차를 끝낸다 */
    static final int MAX_CONSECUTIVE_FAILURES = 5;

    private final ApiKeyRepository apiKeyRepository;
    private final ApiKeyService apiKeyService;
    private final ApiKeyCreatedNotifier apiKeyCreatedNotifier;

    public ApiKeySyncScheduler(final ApiKeyRepository apiKeyRepository, final ApiKeyService apiKeyService,
                               final ApiKeyCreatedNotifier apiKeyCreatedNotifier) {
        this.apiKeyRepository = apiKeyRepository;
        this.apiKeyService = apiKeyService;
        this.apiKeyCreatedNotifier = apiKeyCreatedNotifier;
    }

    /* 사용자마다 트랜잭션을 나눈다. 한 사용자가 실패해도 나머지는 계속한다 */
    @Scheduled(initialDelay = 0, fixedDelay = INTERVAL_MS)
    public void syncLiveKeys() {
        final List<String> userIds = apiKeyRepository.findEnabledUserIdsWithLiveKeys();
        int synced = 0;
        int failed = 0;
        int consecutiveFailures = 0;
        for (String userId : userIds) {
            try {
                synced += apiKeyService.syncUser(userId);
                consecutiveFailures = 0;
            } catch (RuntimeException e) {
                failed++;
                consecutiveFailures++;
                log.warn("[ApiKeySyncScheduler] API 키를 Redis에 다시 쓰지 못함, 다음 주기에 다시 함 - userId: {}, 원인: {}",
                        userId, e.getClass().getSimpleName());
                if (consecutiveFailures == MAX_CONSECUTIVE_FAILURES) {
                    log.error("[ApiKeySyncScheduler] 연달아 {}번 실패해 이번 회차를 끝냄", consecutiveFailures);
                    break;
                }
            }
        }
        log.info("[ApiKeySyncScheduler] API 키를 Redis에 다시 씀 - 키: {}개, 실패한 사용자: {}명", synced, failed);
        apiKeyCreatedNotifier.sendPending();
    }
}
