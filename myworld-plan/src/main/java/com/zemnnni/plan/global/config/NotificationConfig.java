/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationConfig
 * @작성일 : 2026-07-28
 * @설명 : 마감일 알림 스케줄러 빈 등록 (HolidayConfig와 동일 패턴 - @EnableScheduling은 이미 앱 전역에서 활성화됨)
 */
package com.zemnnni.plan.global.config;

import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventNotificationLogRepository;
import com.zemnnni.plan.domain.notification.service.DueDateNotificationScheduler;
import com.zemnnni.plan.domain.notification.service.EventDueNotificationScheduler;
import com.zemnnni.plan.domain.notification.service.NotificationService;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.domain.todo.repository.PlanTodoNotificationLogRepository;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.time.Clock;

@Configuration
public class NotificationConfig {

    @Bean
    public DueDateNotificationScheduler dueDateNotificationScheduler(PlanEventTodoRepository todoRepository, PlanEventAssigneeRepository eventAssigneeRepository,
                                                                       PlanUserSettingRepository userSettingRepository,
                                                                       PlanTodoNotificationLogRepository todoNotificationLogRepository,
                                                                       NotificationService notificationService, Clock clock) {
        return new DueDateNotificationScheduler(todoRepository, eventAssigneeRepository, userSettingRepository, todoNotificationLogRepository, notificationService, clock);
    }

    @Bean
    public EventDueNotificationScheduler eventDueNotificationScheduler(PlanEventRepository eventRepository, PlanEventAssigneeRepository eventAssigneeRepository,
                                                                         PlanCalendarMemberRepository memberRepository, PlanUserSettingRepository userSettingRepository,
                                                                         PlanEventNotificationLogRepository eventNotificationLogRepository,
                                                                         NotificationService notificationService, Clock clock) {
        return new EventDueNotificationScheduler(eventRepository, eventAssigneeRepository, memberRepository, userSettingRepository, eventNotificationLogRepository, notificationService, clock);
    }
}
