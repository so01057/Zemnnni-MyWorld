/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreatedNotifier
 * @작성일 : 2026-12-31
 * @설명 : 개인 API 키가 만들어졌다고 계정 주인에게 알린다(T-159g). 보낸 시각(notified_dt)이 빈 키가 보낼 목록이다.
 *         만든 트랜잭션이 커밋된 뒤 바로 한 번 보내고, 보내지 못한 것은 ApiKeySyncScheduler의 주기가 다시 보낸다.
 *         보낸 뒤 적기 전에 내려가면 한 번 더 가지만 dedupeKey가 같아 받는 쪽이 하나만 남긴다.
 *         알림과 로그에 키 원문, 앞 8자, 해시를 넣지 않는다
 */
package com.zemnnni.auth.domain.apikey.service;

import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import com.zemnnni.auth.domain.apikey.support.NotificationEvent;
import com.zemnnni.auth.domain.apikey.support.NotificationEventPublisher;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.time.Clock;
import java.time.LocalDateTime;

@Slf4j
@Component
public class ApiKeyCreatedNotifier {

    static final String TYPE = "apikey.created";

    private final ApiKeyRepository apiKeyRepository;
    private final NotificationEventPublisher publisher;
    private final Clock clock;

    public ApiKeyCreatedNotifier(final ApiKeyRepository apiKeyRepository, final NotificationEventPublisher publisher, final Clock clock) {
        this.apiKeyRepository = apiKeyRepository;
        this.publisher = publisher;
        this.clock = clock;
    }

    /* 만든 트랜잭션이 커밋된 뒤에 부른다. 실패해도 예외를 던지지 않고, 보냈는지를 돌려준다 */
    public boolean send(final ApiKey apiKey) {
        try {
            publisher.publish(NotificationEvent.important(apiKey.getUserId(), NotificationEvent.SERVICE_SYSTEM, TYPE,
                    "새 API 키가 만들어졌어요",
                    "이름: " + apiKey.getName() + "\n내가 만든 것이 아니면 홈의 개발자 센터에서 바로 끊고 비밀번호를 바꾸세요.",
                    TYPE + ":" + apiKey.getId(), apiKey.getCreateDt().atZone(clock.getZone()).toInstant()));
            apiKeyRepository.updateNotifiedDt(apiKey.getId(), LocalDateTime.now(clock));
            return true;
        } catch (RuntimeException e) {
            log.warn("[ApiKeyCreatedNotifier] API 키 알림을 보내지 못함, 다음 주기에 다시 보냄 - keyId: {}, 원인: {}",
                    apiKey.getId(), e.getClass().getSimpleName());
            return false;
        }
    }

    /* 보내지 못한 알림을 오래된 것부터 다시 보낸다. 끊은 키도 보낸다. Redis가 답하지 않으면 하나마다 기다리지 않게 하나라도 실패하면 그 회차를 끝낸다 */
    public void sendPending() {
        for (ApiKey apiKey : apiKeyRepository.findTop100ByNotifiedDtIsNullOrderByCreateDtAscIdAsc()) {
            if (!send(apiKey)) {
                return;
            }
        }
    }
}
