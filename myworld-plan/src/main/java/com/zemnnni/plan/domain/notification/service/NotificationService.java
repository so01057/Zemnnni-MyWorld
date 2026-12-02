/* ==========================================================================
   [myworld-plan] 인앱 알림 센터 + 발송 진입점 비즈니스 로직 처리 클래스 (NotificationService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.notification.service;

import org.springframework.context.ApplicationEventPublisher;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.notification.dto.NotificationResponse;
import com.zemnnni.plan.domain.notification.entity.PlanNotification;
import com.zemnnni.plan.domain.notification.event.PushRequestedEvent;
import com.zemnnni.plan.domain.notification.repository.PlanNotificationRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class NotificationService {

    private final PlanNotificationRepository notificationRepository;
    private final ApplicationEventPublisher eventPublisher;

    /* 수동 생성자 주입 강제 표준 준수 */
    public NotificationService(PlanNotificationRepository notificationRepository, ApplicationEventPublisher eventPublisher) {
        this.notificationRepository = notificationRepository;
        this.eventPublisher         = eventPublisher;
    }

    public List<NotificationResponse> getNotifications(final String userId) {
        return notificationRepository.findTop30ByUserIdOrderByCreateDtDesc(userId).stream()
                .map(NotificationResponse::of)
                .collect(Collectors.toList());
    }

    public long getUnreadCount(final String userId) {
        return notificationRepository.countByUserIdAndReadYn(userId, YnUtils.N);
    }

    /**
     * 알림 발송 진입점 - 인앱 알림 로그를 남기고(항상), 그 유저가 웹 푸시를 구독 중이면 추가로 푸시도 보낸다.
     * 스케줄러 등 다른 도메인에서는 이 메서드 하나만 호출하면 된다.
     */
    @Transactional
    public void notify(final String userId, final String title, final String body, final String eventId) {
        final PlanNotification notification = PlanNotification.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .title(title)
                .body(body)
                .eventId(eventId)
                .readYn(YnUtils.N)
                .build();
        notificationRepository.save(notification);

        /* 푸시(외부 HTTP)는 트랜잭션 커밋 뒤에 보낸다(PushNotificationListener) */
        eventPublisher.publishEvent(new PushRequestedEvent(userId, title, body, eventId));
        log.info("[NotificationService] 알림 저장·푸시 예약 완료 - User: {}, title: {}", userId, title);
    }

    @Transactional
    public void markRead(final String id, final String userId) {
        final PlanNotification notification = notificationRepository.findByIdAndUserId(id, userId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.NOTIFICATION_NOT_FOUND));
        notification.setReadYn(YnUtils.Y);
        notificationRepository.save(notification);
    }

    @Transactional
    public void markAllRead(final String userId) {
        final List<PlanNotification> unread = notificationRepository.findAllByUserIdAndReadYn(userId, YnUtils.N);
        for (PlanNotification notification : unread) {
            notification.setReadYn(YnUtils.Y);
        }
        notificationRepository.saveAll(unread);
    }
}
