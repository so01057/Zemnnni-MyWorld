package com.zemnnni.plan.domain.notification.support;

import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;

import java.time.Duration;
import java.time.LocalTime;

/**
 * @작성자 : zemnnni
 * @파일명 : NotificationWindow
 * @작성일 : 2026-10-28
 * @설명 : 알림 스케줄러(10분 주기)가 지금 사용자에게 보낼 차례인지 판정한다. 사용자가 정한 알림 시각(없으면 09:00)부터
 *        한 주기(10분) 안이면 보낸다. 마감 알림·일정 알림 스케줄러 공용. 알림 끄기 같은 종류별 설정은 각 스케줄러가 따로 본다.
 */
public final class NotificationWindow {

    /* 스케줄러 실행 주기(분) — 스케줄러의 10분 주기 cron과 맞춘다 */
    public static final int CHECK_INTERVAL_MINUTES = 10;
    public static final LocalTime DEFAULT_NOTIFICATION_TIME = LocalTime.of(9, 0);

    private NotificationWindow() {
    }

    /* now는 사용자 시간대(현재 KST) 기준 시각 */
    public static boolean isOpen(final PlanUserSetting setting, final LocalTime now) {
        final LocalTime target = (setting != null && setting.getNotificationTime() != null)
                ? setting.getNotificationTime() : DEFAULT_NOTIFICATION_TIME;
        final long diffMinutes = Duration.between(target, now).toMinutes();
        return diffMinutes >= 0 && diffMinutes < CHECK_INTERVAL_MINUTES;
    }
}
