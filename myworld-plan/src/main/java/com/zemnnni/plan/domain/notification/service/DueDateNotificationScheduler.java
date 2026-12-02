/**
 * @작성자 : jaemin.shin
 * @파일명 : DueDateNotificationScheduler
 * @작성일 : 2026-07-28
 * @설명 : 할 일 마감일(D-1/D-day) 알림을 담당자 개인화 발송 시각에 맞춰 보내는 배치 스케줄러.
 *         담당자마다 발송 시각(PlanUserSetting.notificationTime)이 다를 수 있어 10분 간격으로 깨어나
 *         "지금이 그 사람의 발송 시각 버킷인지"를 매번 확인한다. HolidaySyncScheduler와 동일한 패턴
 *         (플레인 클래스 + Config에서 @Bean 수동 등록).
 */
package com.zemnnni.plan.domain.notification.service;

import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.notification.support.NotificationWindow;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.domain.todo.entity.PlanEventTodo;
import com.zemnnni.plan.domain.todo.entity.PlanTodoNotificationLog;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.domain.todo.repository.PlanTodoNotificationLogRepository;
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
public class DueDateNotificationScheduler {

    /* 서버(컨테이너)는 UTC로 돌지만 사용자는 전부 한국 시각 기준이라 명시적으로 고정 - 안 그러면
       사용자가 "09:00"으로 설정해도 실제로는 UTC 09:00(한국 시각 18:00)에 발송돼버린다 */
    private static final ZoneId KST = ZoneId.of("Asia/Seoul");

    private final PlanEventTodoRepository todoRepository;
    private final PlanEventAssigneeRepository eventAssigneeRepository;
    private final PlanUserSettingRepository userSettingRepository;
    private final PlanTodoNotificationLogRepository todoNotificationLogRepository;
    private final NotificationService notificationService;
    private final Clock clock;

    public DueDateNotificationScheduler(PlanEventTodoRepository todoRepository, PlanEventAssigneeRepository eventAssigneeRepository,
                                         PlanUserSettingRepository userSettingRepository, PlanTodoNotificationLogRepository todoNotificationLogRepository,
                                         NotificationService notificationService, Clock clock) {
        this.todoRepository                = todoRepository;
        this.eventAssigneeRepository       = eventAssigneeRepository;
        this.userSettingRepository         = userSettingRepository;
        this.todoNotificationLogRepository = todoNotificationLogRepository;
        this.notificationService           = notificationService;
        this.clock                         = clock.withZone(KST);
    }

    @Scheduled(cron = "0 */10 * * * *")
    public void checkDueDates() {
        try {
            runCheck();
        } catch (Exception e) {
            log.error("[DueDateNotificationScheduler] 마감일 알림 체크 실패", e);
        }
    }

    /* 테스트에서 고정 Clock으로 직접 호출한다 */
    void runCheck() {
        final LocalDate today = LocalDate.now(clock);
        final LocalDate tomorrow = today.plusDays(1);
        final LocalTime now = LocalTime.now(clock).withSecond(0).withNano(0);

        final List<PlanEventTodo> candidates = todoRepository.findAllByDoneYnAndDueDateIn(YnUtils.N, List.of(today, tomorrow));
        if (candidates.isEmpty()) {
            return;
        }

        /* 같은 담당자가 여러 할 일에 걸쳐 나올 수 있어 이번 실행 동안 개인화 설정을 캐싱 */
        final Map<String, PlanUserSetting> settingCache = new HashMap<>();
        int sentCount = 0;

        for (PlanEventTodo todo : candidates) {
            final List<String> assigneeUserIds = eventAssigneeRepository.findAllByEventId(todo.getEventId()).stream()
                    .map(PlanEventAssignee::getUserId)
                    .toList();
            if (assigneeUserIds.isEmpty()) {
                continue; /* 담당자 없는 할 일은 알림 대상 아님(폴백 없음) */
            }

            final boolean isDueToday = todo.getDueDate().isEqual(today);
            final String label = isDueToday ? "오늘" : "내일";

            for (String userId : assigneeUserIds) {
                if (todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate(todo.getId(), userId, today)) {
                    continue;
                }
                final PlanUserSetting setting = settingCache.computeIfAbsent(userId,
                        uid -> userSettingRepository.findByUserId(uid).orElse(null));
                if (isDueDateNotificationOff(setting) || !NotificationWindow.isOpen(setting, now)) {
                    continue;
                }

                notificationService.notify(userId, "마감 임박", label + " 마감: " + todo.getContent(), todo.getEventId());
                todoNotificationLogRepository.save(PlanTodoNotificationLog.builder()
                        .id(UlidUtils.generate())
                        .todoId(todo.getId())
                        .userId(userId)
                        .notifiedDate(today)
                        .build());
                sentCount++;
            }
        }

        if (sentCount > 0) {
            log.info("[DueDateNotificationScheduler] 마감일 알림 {}건 발송 완료", sentCount);
        }
    }

    /* 사용자가 할 일 마감 알림을 끈 경우(null이면 켜짐) */
    private boolean isDueDateNotificationOff(final PlanUserSetting setting) {
        return setting != null && YnUtils.isN(setting.getDueDateNotificationYn());
    }
}
