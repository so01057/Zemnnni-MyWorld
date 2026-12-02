package com.zemnnni.plan.domain.notification.service;

import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.domain.todo.entity.PlanEventTodo;
import com.zemnnni.plan.domain.todo.entity.PlanTodoNotificationLog;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.domain.todo.repository.PlanTodoNotificationLogRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.ArgumentCaptor;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.Clock;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalTime;
import java.time.ZoneOffset;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : DueDateNotificationSchedulerTest
 * @작성일 : 2026-10-24
 * @설명 : 할 일 마감 알림(D-1) 대상 선정 — 서버가 UTC로 돌아도 "오늘·내일"과 알림 시각은 한국 시각 기준인지,
 *        알림 시각 창(10분)·중복 방지·사용자 끄기 설정을 지키는지 고정 Clock으로 검증 (B-1 ②, B-3)
 */
@ExtendWith(MockitoExtension.class)
class DueDateNotificationSchedulerTest {

    private static final String USER_ID = "01hqp15user000000000000000";
    private static final LocalDate KST_TODAY = LocalDate.of(2026, 10, 24);

    @Mock private PlanEventTodoRepository todoRepository;
    @Mock private PlanEventAssigneeRepository eventAssigneeRepository;
    @Mock private PlanUserSettingRepository userSettingRepository;
    @Mock private PlanTodoNotificationLogRepository todoNotificationLogRepository;
    @Mock private NotificationService notificationService;

    /* 서버 시계는 UTC(컨테이너와 같게) */
    private DueDateNotificationScheduler schedulerAt(final String utcInstant) {
        Clock clock = Clock.fixed(Instant.parse(utcInstant), ZoneOffset.UTC);
        return new DueDateNotificationScheduler(todoRepository, eventAssigneeRepository, userSettingRepository,
                todoNotificationLogRepository, notificationService, clock);
    }

    private PlanEventTodo todoDue(final LocalDate dueDate) {
        return PlanEventTodo.builder().id("todo1").eventId("event1").content("보고서 제출").doneYn("N").dueDate(dueDate).build();
    }

    private void assigneeIs(final String userId) {
        given(eventAssigneeRepository.findAllByEventId("event1"))
                .willReturn(List.of(PlanEventAssignee.builder().id("a1").eventId("event1").userId(userId).build()));
    }

    @Test
    @DisplayName("UTC 00:05(한국 09:05)에 오늘 마감인 할 일의 담당자에게 기본 09:00 창 안에서 알리고 발송 기록을 남긴다")
    void notifiesWithinDefaultWindow() {
        /* given */
        given(todoRepository.findAllByDoneYnAndDueDateIn("N", List.of(KST_TODAY, KST_TODAY.plusDays(1))))
                .willReturn(List.of(todoDue(KST_TODAY)));
        assigneeIs(USER_ID);
        given(todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate("todo1", USER_ID, KST_TODAY)).willReturn(false);
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        /* when */
        schedulerAt("2026-10-24T00:05:00Z").runCheck();

        /* then */
        verify(notificationService).notify(USER_ID, "마감 임박", "오늘 마감: 보고서 제출", "event1");
        ArgumentCaptor<PlanTodoNotificationLog> log = ArgumentCaptor.forClass(PlanTodoNotificationLog.class);
        verify(todoNotificationLogRepository).save(log.capture());
        assertThat(log.getValue().getNotifiedDate()).isEqualTo(KST_TODAY);
    }

    @Test
    @DisplayName("UTC 날짜가 아직 어제여도(UTC 23:55 = 한국 08:55) 대상 날짜는 한국 기준 오늘·내일이고, 09:00 전이라 보내지 않는다")
    void usesKoreanDateAndWaitsForWindow() {
        /* given */
        given(todoRepository.findAllByDoneYnAndDueDateIn("N", List.of(KST_TODAY, KST_TODAY.plusDays(1))))
                .willReturn(List.of(todoDue(KST_TODAY.plusDays(1))));
        assigneeIs(USER_ID);
        given(todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate("todo1", USER_ID, KST_TODAY)).willReturn(false);
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.empty());

        /* when */
        schedulerAt("2026-10-23T23:55:00Z").runCheck();

        /* then */
        verify(notificationService, never()).notify(anyString(), anyString(), anyString(), anyString());
    }

    @Test
    @DisplayName("사용자 알림 시각(07:30) 창 안이면 내일 마감도 '내일'로 알린다")
    void customNotificationTime() {
        /* given: 한국 07:35 */
        given(todoRepository.findAllByDoneYnAndDueDateIn("N", List.of(KST_TODAY, KST_TODAY.plusDays(1))))
                .willReturn(List.of(todoDue(KST_TODAY.plusDays(1))));
        assigneeIs(USER_ID);
        given(todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate("todo1", USER_ID, KST_TODAY)).willReturn(false);
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.of(
                PlanUserSetting.builder().id("s1").userId(USER_ID).notificationTime(LocalTime.of(7, 30)).build()));

        /* when */
        schedulerAt("2026-10-23T22:35:00Z").runCheck();

        /* then */
        verify(notificationService).notify(USER_ID, "마감 임박", "내일 마감: 보고서 제출", "event1");
    }

    @Test
    @DisplayName("오늘 이미 보낸 할 일과, 알림을 끈 사용자에게는 보내지 않는다")
    void skipsAlreadyNotifiedAndDisabled() {
        /* given: 이미 발송 */
        given(todoRepository.findAllByDoneYnAndDueDateIn("N", List.of(KST_TODAY, KST_TODAY.plusDays(1))))
                .willReturn(List.of(todoDue(KST_TODAY)));
        assigneeIs(USER_ID);
        given(todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate("todo1", USER_ID, KST_TODAY)).willReturn(true);

        /* when */
        schedulerAt("2026-10-24T00:05:00Z").runCheck();

        /* then */
        verify(notificationService, never()).notify(anyString(), anyString(), anyString(), anyString());
        verify(todoNotificationLogRepository, never()).save(any());
    }

    @Test
    @DisplayName("알림 끄기(dueDateNotificationYn=N) 사용자에게는 창 안이어도 보내지 않는다")
    void respectsDisabledSetting() {
        /* given */
        given(todoRepository.findAllByDoneYnAndDueDateIn("N", List.of(KST_TODAY, KST_TODAY.plusDays(1))))
                .willReturn(List.of(todoDue(KST_TODAY)));
        assigneeIs(USER_ID);
        given(todoNotificationLogRepository.existsByTodoIdAndUserIdAndNotifiedDate("todo1", USER_ID, KST_TODAY)).willReturn(false);
        given(userSettingRepository.findByUserId(USER_ID)).willReturn(Optional.of(
                PlanUserSetting.builder().id("s1").userId(USER_ID).dueDateNotificationYn("N").build()));

        /* when */
        schedulerAt("2026-10-24T00:05:00Z").runCheck();

        /* then */
        verify(notificationService, never()).notify(anyString(), anyString(), anyString(), anyString());
    }
}
