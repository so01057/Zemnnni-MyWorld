/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalCleanupService
 * @작성일 : 2026-12-07
 * @설명 : 탈퇴한 회원의 plan 데이터를 지운다 (DM-1). 여러 번 불려도 결과가 같다.
 *         캘린더는 CalendarService.releaseCalendarsOf가 주인 이전·삭제·나가기를 맡고, 여기서는 개인 데이터(알림, 설정, 푸시 구독,
 *         생리 기록과 공유, 담당자 지정, 정회원)를 지운다. 다른 멤버와 함께 보는 일정·댓글은 남긴다(작성자는 auth에서 "탈퇴한 회원"으로 보인다)
 */
package com.zemnnni.plan.domain.membership.service;

import com.zemnnni.common.withdrawal.UserWithdrawalHandler;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventNotificationLogRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.membership.repository.ServiceMemberRepository;
import com.zemnnni.plan.domain.notification.repository.PlanNotificationRepository;
import com.zemnnni.plan.domain.period.repository.PlanPeriodMarkerRepository;
import com.zemnnni.plan.domain.periodshare.repository.PlanPeriodShareRepository;
import com.zemnnni.plan.domain.push.repository.PlanPushSubscriptionRepository;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.domain.todo.repository.PlanTodoNotificationLogRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Slf4j
@Service
public class UserWithdrawalCleanupService implements UserWithdrawalHandler {

    private final CalendarService calendarService;
    private final PlanEventAssigneeRepository eventAssigneeRepository;
    private final PlanRecurrenceRuleAssigneeRepository ruleAssigneeRepository;
    private final PlanEventNotificationLogRepository eventNotificationLogRepository;
    private final PlanTodoNotificationLogRepository todoNotificationLogRepository;
    private final PlanNotificationRepository notificationRepository;
    private final PlanPushSubscriptionRepository pushSubscriptionRepository;
    private final PlanUserSettingRepository userSettingRepository;
    private final PlanPeriodMarkerRepository periodMarkerRepository;
    private final PlanPeriodShareRepository periodShareRepository;
    private final ServiceMemberRepository serviceMemberRepository;

    public UserWithdrawalCleanupService(CalendarService calendarService,
                                        PlanEventAssigneeRepository eventAssigneeRepository,
                                        PlanRecurrenceRuleAssigneeRepository ruleAssigneeRepository,
                                        PlanEventNotificationLogRepository eventNotificationLogRepository,
                                        PlanTodoNotificationLogRepository todoNotificationLogRepository,
                                        PlanNotificationRepository notificationRepository,
                                        PlanPushSubscriptionRepository pushSubscriptionRepository,
                                        PlanUserSettingRepository userSettingRepository,
                                        PlanPeriodMarkerRepository periodMarkerRepository,
                                        PlanPeriodShareRepository periodShareRepository,
                                        ServiceMemberRepository serviceMemberRepository) {
        this.calendarService = calendarService;
        this.eventAssigneeRepository = eventAssigneeRepository;
        this.ruleAssigneeRepository = ruleAssigneeRepository;
        this.eventNotificationLogRepository = eventNotificationLogRepository;
        this.todoNotificationLogRepository = todoNotificationLogRepository;
        this.notificationRepository = notificationRepository;
        this.pushSubscriptionRepository = pushSubscriptionRepository;
        this.userSettingRepository = userSettingRepository;
        this.periodMarkerRepository = periodMarkerRepository;
        this.periodShareRepository = periodShareRepository;
        this.serviceMemberRepository = serviceMemberRepository;
    }

    @Override
    @Transactional
    public void onUserWithdrawn(final String userId) {
        CalendarService.CalendarRelease calendars = calendarService.releaseCalendarsOf(userId);
        /* 멤버가 아닌 캘린더에 남은 담당자 지정(V3 이전 잔재 등)까지 지운다 */
        int assignees = eventAssigneeRepository.deleteAllByUserIdInBulk(userId) + ruleAssigneeRepository.deleteAllByUserIdInBulk(userId);
        int logs = eventNotificationLogRepository.deleteAllByUserIdInBulk(userId) + todoNotificationLogRepository.deleteAllByUserIdInBulk(userId);
        int notifications = notificationRepository.deleteAllByUserIdInBulk(userId);
        int pushes = pushSubscriptionRepository.deleteAllByUserIdInBulk(userId);
        int settings = userSettingRepository.deleteAllByUserIdInBulk(userId);
        int markers = periodMarkerRepository.deleteAllByUserIdInBulk(userId);
        int shares = periodShareRepository.deleteAllByOwnerOrViewer(userId);
        int members = serviceMemberRepository.deleteAllByUserIdInBulk(userId);
        log.info("[UserWithdrawalCleanupService] 탈퇴 회원 데이터 삭제 - userId: {}, 캘린더 이전/삭제/나감: {}/{}/{}, 남은 담당자: {}, 알림 기록: {}, 알림: {}, 푸시 구독: {}, 설정: {}, 생리 기록: {}, 공유: {}, 정회원: {}",
                userId, calendars.transferred(), calendars.purged(), calendars.left(), assignees, logs, notifications, pushes, settings, markers, shares, members);
    }
}
