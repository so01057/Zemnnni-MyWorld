package com.zemnnni.plan.domain.notification.event;

import com.zemnnni.plan.domain.push.service.PushSenderService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.event.TransactionPhase;
import org.springframework.transaction.event.TransactionalEventListener;

/**
 * @작성자 : zemnnni
 * @파일명 : PushNotificationListener
 * @작성일 : 2026-10-24
 * @설명 : 알림을 저장한 트랜잭션이 커밋된 뒤 Web Push를 보낸다. - 외부 HTTP 호출이 일정 등록 등의 DB 트랜잭션을 붙잡지 않는다. - 롤백된 일정에 대한 푸시가 나가지 않는다. 만료 구독 삭제가 있어 새 트랜잭션(REQUIRES_NEW)에서 실행한다(AFTER_COMMIT 시점의 원래 트랜잭션에는 쓸 수 없음). 발송 실패는 여기서 로그만 남기고 삼킨다 — 이미 커밋된 요청을 실패로 돌리지 않기 위해서다.
 */
@Slf4j
@Component
public class PushNotificationListener {

    private final PushSenderService pushSenderService;

    public PushNotificationListener(final PushSenderService pushSenderService) {
        this.pushSenderService = pushSenderService;
    }

    @TransactionalEventListener(phase = TransactionPhase.AFTER_COMMIT, fallbackExecution = true)
    @Transactional(propagation = Propagation.REQUIRES_NEW)
    public void onPushRequested(final PushRequestedEvent event) {
        try {
            pushSenderService.sendToUser(event.userId(), event.title(), event.body(), event.eventId());
        } catch (RuntimeException e) {
            log.error("[PushNotificationListener] 커밋 후 푸시 발송 실패 userId={}", event.userId(), e);
        }
    }
}
