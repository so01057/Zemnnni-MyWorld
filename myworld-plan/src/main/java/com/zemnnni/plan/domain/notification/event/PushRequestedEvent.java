package com.zemnnni.plan.domain.notification.event;

/**
 * @작성자 : zemnnni
 * @파일명 : PushRequestedEvent
 * @작성일 : 2026-10-24
 * @설명 : 알림 저장과 함께 발행하는 푸시 발송 요청. 트랜잭션이 커밋된 뒤에만 실제 발송한다(PushNotificationListener).
 */
public record PushRequestedEvent(String userId, String title, String body, String eventId) {
}
