package com.zemnnni.plan.domain.event.service;

import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceExclusionRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleRepository;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.domain.notification.service.NotificationService;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.http.HttpStatus;
import org.springframework.web.server.ResponseStatusException;

import java.time.LocalDate;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : EventServiceTest
 * @작성일 : 2026-10-23
 * @설명 : 할 일·댓글 API가 기대는 resolveOrMaterialize / findMaterializedIfExists가 일반 일정 ID에서도
 *        캘린더 멤버 검사를 하는지, 멤버의 동작(일반 ID·가상 회차)은 그대로인지 검증 (A-2b TC-001~005)
 */
@ExtendWith(MockitoExtension.class)
class EventServiceTest {

    private static final String CALENDAR_ID = "01hqp15calendar00000000000";
    private static final String EVENT_ID = "01hqp15event00000000000000";
    private static final String RULE_ID = "01hqp15rule000000000000000";
    private static final LocalDate PATTERN_DATE = LocalDate.of(2026, 10, 20);
    private static final String VIRTUAL_ID = RULE_ID + "~" + PATTERN_DATE;
    private static final String MEMBER_ID = "01hqp15member0000000000000";
    private static final String OUTSIDER_ID = "01hqp15outsider00000000000";

    @Mock private PlanEventRepository eventRepository;
    @Mock private PlanEventAssigneeRepository eventAssigneeRepository;
    @Mock private PlanCalendarMemberRepository memberRepository;
    @Mock private CalendarService calendarService;
    @Mock private PlanEventCommentRepository eventCommentRepository;
    @Mock private PlanEventTodoRepository eventTodoRepository;
    @Mock private PlanHolidayRepository holidayRepository;
    @Mock private PlanRecurrenceRuleRepository recurrenceRuleRepository;
    @Mock private PlanRecurrenceExclusionRepository recurrenceExclusionRepository;
    @Mock private PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository;
    @Mock private RecurrenceExpansionService recurrenceExpansionService;
    @Mock private NotificationService notificationService;

    @InjectMocks
    private EventService eventService;

    private PlanEvent event() {
        return PlanEvent.builder().id(EVENT_ID).calendarId(CALENDAR_ID).title("회의").build();
    }

    private void outsiderIsRejected() {
        willThrow(new ResponseStatusException(HttpStatus.FORBIDDEN, "해당 캘린더에 대한 접근 권한이 없습니다."))
                .given(calendarService).requireMembership(CALENDAR_ID, OUTSIDER_ID);
    }

    @Test
    @DisplayName("비멤버가 일반 일정 ID로 실체화·조회를 요청하면 403으로 거부되고 아무것도 저장되지 않는다")
    void resolveOrMaterializeRejectsOutsiderOnRegularId() {
        /* given */
        given(eventRepository.findById(EVENT_ID)).willReturn(Optional.of(event()));
        outsiderIsRejected();

        /* when & then */
        assertThatThrownBy(() -> eventService.resolveOrMaterialize(EVENT_ID, OUTSIDER_ID))
                .isInstanceOf(ResponseStatusException.class)
                .extracting(e -> ((ResponseStatusException) e).getStatusCode())
                .isEqualTo(HttpStatus.FORBIDDEN);
        verify(eventRepository, never()).save(any());
    }

    @Test
    @DisplayName("비멤버가 일반 일정 ID로 실체화 여부 조회를 요청하면 403으로 거부된다")
    void findMaterializedIfExistsRejectsOutsiderOnRegularId() {
        /* given */
        given(eventRepository.findById(EVENT_ID)).willReturn(Optional.of(event()));
        outsiderIsRejected();

        /* when & then */
        assertThatThrownBy(() -> eventService.findMaterializedIfExists(EVENT_ID, OUTSIDER_ID))
                .isInstanceOf(ResponseStatusException.class)
                .extracting(e -> ((ResponseStatusException) e).getStatusCode())
                .isEqualTo(HttpStatus.FORBIDDEN);
    }

    @Test
    @DisplayName("멤버가 일반 일정 ID로 요청하면 두 메서드 모두 그 일정을 반환한다")
    void memberGetsRegularEvent() {
        /* given */
        given(eventRepository.findById(EVENT_ID)).willReturn(Optional.of(event()));

        /* when */
        PlanEvent resolved = eventService.resolveOrMaterialize(EVENT_ID, MEMBER_ID);
        PlanEvent found = eventService.findMaterializedIfExists(EVENT_ID, MEMBER_ID);

        /* then */
        assertThat(resolved.getId()).isEqualTo(EVENT_ID);
        assertThat(found.getId()).isEqualTo(EVENT_ID);
        verify(calendarService, times(2)).requireMembership(CALENDAR_ID, MEMBER_ID);
    }

    @Test
    @DisplayName("비멤버가 가상 회차 ID로 요청하면 기존처럼 거부되고 회차가 실체화되지 않는다")
    void resolveOrMaterializeRejectsOutsiderOnVirtualId() {
        /* given */
        given(recurrenceRuleRepository.findById(RULE_ID))
                .willReturn(Optional.of(PlanRecurrenceRule.builder().id(RULE_ID).calendarId(CALENDAR_ID).build()));
        outsiderIsRejected();

        /* when & then */
        assertThatThrownBy(() -> eventService.resolveOrMaterialize(VIRTUAL_ID, OUTSIDER_ID))
                .isInstanceOf(ResponseStatusException.class);
        verify(eventRepository, never()).save(any());
    }

    @Test
    @DisplayName("멤버가 아직 실체화되지 않은 가상 회차를 조회하면 기존처럼 null을 반환한다")
    void memberGetsNullForUnmaterializedVirtualId() {
        /* given */
        given(recurrenceRuleRepository.findById(RULE_ID))
                .willReturn(Optional.of(PlanRecurrenceRule.builder().id(RULE_ID).calendarId(CALENDAR_ID).build()));
        given(eventRepository.findByRecurrenceRuleIdAndOriginalLocdate(RULE_ID, PATTERN_DATE)).willReturn(Optional.empty());

        /* when */
        PlanEvent found = eventService.findMaterializedIfExists(VIRTUAL_ID, MEMBER_ID);

        /* then */
        assertThat(found).isNull();
        verify(calendarService).requireMembership(CALENDAR_ID, MEMBER_ID);
    }
}
