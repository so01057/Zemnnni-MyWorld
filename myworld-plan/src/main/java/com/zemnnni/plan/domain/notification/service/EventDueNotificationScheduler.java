/**
 * @작성자 : jaemin.shin
 * @파일명 : EventDueNotificationScheduler
 * @작성일 : 2026-08-13
 * @설명 : 일정(PlanEvent) 시작 하루 전(D-1) 알림을 담당자 개인화 발송 시각에 맞춰 보내는 배치 스케줄러.
 *         DueDateNotificationScheduler와 동일한 패턴(플레인 클래스 + Config에서 @Bean 수동 등록,
 *         10분 간격으로 깨어나 "지금이 그 사람의 발송 시각 버킷인지" 확인).
 *         가상 회차(아직 실체화되지 않은 반복 일정)는 DB row가 없어 이 스케줄러의 대상이 아니다.
 *         일정에 담당자가 지정돼 있으면 담당자에게만, 없으면 캘린더 멤버 전원에게 보낸다 -
 *         담당자 없는 일정은 캘린더 전체가 보는 공용 일정으로 취급.
 */
package com.zemnnni.plan.domain.notification.service;

import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import com.zemnnni.plan.domain.event.entity.PlanEventNotificationLog;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventNotificationLogRepository;
import com.zemnnni.plan.domain.notification.support.NotificationWindow;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;

import java.time.LocalDate;
import java.time.LocalTime;
import java.time.Clock;
import java.time.ZoneId;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

@Slf4j
public class EventDueNotificationScheduler {

    /* 서버(컨테이너)는 UTC로 돌지만 사용자는 전부 한국 시각 기준이라 명시적으로 고정 */
    private static final ZoneId KST = ZoneId.of("Asia/Seoul");

    private final PlanEventRepository eventRepository;
    private final PlanEventAssigneeRepository eventAssigneeRepository;
    private final PlanCalendarMemberRepository memberRepository;
    private final PlanUserSettingRepository userSettingRepository;
    private final PlanEventNotificationLogRepository eventNotificationLogRepository;
    private final NotificationService notificationService;
    private final Clock clock;

    public EventDueNotificationScheduler(PlanEventRepository eventRepository, PlanEventAssigneeRepository eventAssigneeRepository,
                                          PlanCalendarMemberRepository memberRepository, PlanUserSettingRepository userSettingRepository,
                                          PlanEventNotificationLogRepository eventNotificationLogRepository,
                                          NotificationService notificationService, Clock clock) {
        this.eventRepository                = eventRepository;
        this.eventAssigneeRepository        = eventAssigneeRepository;
        this.memberRepository               = memberRepository;
        this.userSettingRepository          = userSettingRepository;
        this.eventNotificationLogRepository = eventNotificationLogRepository;
        this.notificationService            = notificationService;
        this.clock                          = clock.withZone(KST);
    }

    @Scheduled(cron = "0 */10 * * * *")
    public void checkTomorrowEvents() {
        try {
            runCheck();
        } catch (Exception e) {
            log.error("[EventDueNotificationScheduler] 일정 D-1 알림 체크 실패", e);
        }
    }

    /* 테스트에서 고정 Clock으로 직접 호출한다 */
    void runCheck() {
        final LocalDate today = LocalDate.now(clock);
        final LocalDate tomorrow = today.plusDays(1);
        final LocalTime now = LocalTime.now(clock).withSecond(0).withNano(0);

        final List<PlanEvent> candidates = eventRepository.findAllByStartDtBetween(tomorrow.atStartOfDay(), tomorrow.atTime(LocalTime.MAX));
        if (candidates.isEmpty()) {
            return;
        }

        /* 같은 수신자가 여러 일정에 걸쳐 나올 수 있어 이번 실행 동안 개인화 설정을 캐싱 */
        final Map<String, PlanUserSetting> settingCache = new HashMap<>();
        int sentCount = 0;

        for (PlanEvent event : candidates) {
            final List<String> assigneeUserIds = eventAssigneeRepository.findAllByEventId(event.getId()).stream()
                    .map(PlanEventAssignee::getUserId)
                    .toList();
            final List<String> recipientUserIds = assigneeUserIds.isEmpty()
                    ? memberRepository.findAllByCalendarId(event.getCalendarId()).stream().map(PlanCalendarMember::getUserId).toList()
                    : assigneeUserIds;

            for (String userId : recipientUserIds) {
                if (eventNotificationLogRepository.existsByEventIdAndUserIdAndNotifiedDate(event.getId(), userId, today)) {
                    continue;
                }
                final PlanUserSetting setting = settingCache.computeIfAbsent(userId,
                        uid -> userSettingRepository.findByUserId(uid).orElse(null));
                if (!NotificationWindow.isOpen(setting, now)) {
                    continue;
                }

                notificationService.notify(userId, "내일 일정", "내일 일정: " + event.getTitle(), event.getId());
                eventNotificationLogRepository.save(PlanEventNotificationLog.builder()
                        .id(UlidUtils.generate())
                        .eventId(event.getId())
                        .userId(userId)
                        .notifiedDate(today)
                        .build());
                sentCount++;
            }
        }

        if (sentCount > 0) {
            log.info("[EventDueNotificationScheduler] 일정 D-1 알림 {}건 발송 완료", sentCount);
        }
    }
}
