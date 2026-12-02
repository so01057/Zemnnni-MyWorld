package com.zemnnni.plan.domain.calendar;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendar;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarRepository;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.global.integration.auth.MemberDisplayNameResolver;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceExclusionRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleRepository;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : CalendarServiceRemoveMemberTest
 * @작성일 : 2026-12-02
 * @설명 : 캘린더에서 나가거나 강퇴된 멤버는 그 캘린더의 일정·반복 규칙 담당자에서도 빠지는지 검증 (DM-1)
 */
@ExtendWith(MockitoExtension.class)
class CalendarServiceRemoveMemberTest {

    private static final String CALENDAR_ID = "01hqp15calendar00000000000";
    private static final String OWNER_ID = "01hqp15owner00000000000000";
    private static final String MEMBER_ID = "01hqp15member0000000000000";

    @Mock private PlanCalendarRepository calendarRepository;
    @Mock private PlanCalendarMemberRepository memberRepository;
    @Mock private PlanEventRepository eventRepository;
    @Mock private PlanEventCommentRepository eventCommentRepository;
    @Mock private PlanEventAssigneeRepository eventAssigneeRepository;
    @Mock private PlanEventTodoRepository eventTodoRepository;
    @Mock private PlanRecurrenceRuleRepository recurrenceRuleRepository;
    @Mock private PlanRecurrenceExclusionRepository recurrenceExclusionRepository;
    @Mock private PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository;
    @Mock private MemberDisplayNameResolver displayNameResolver;

    private CalendarService service;

    @BeforeEach
    void setUp() {
        service = new CalendarService(calendarRepository, memberRepository, eventRepository, eventCommentRepository,
                eventAssigneeRepository, eventTodoRepository, recurrenceRuleRepository, recurrenceExclusionRepository,
                recurrenceRuleAssigneeRepository, displayNameResolver);
        given(calendarRepository.findById(CALENDAR_ID))
                .willReturn(Optional.of(PlanCalendar.builder().id(CALENDAR_ID).ownerId(OWNER_ID).useYn("Y").build()));
    }

    @Test
    @DisplayName("스스로 나가면 멤버십과 함께 그 캘린더의 일정·규칙 담당자에서 빠진다")
    void selfLeaveRemovesAssignees() {
        /* given */
        given(memberRepository.findByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID)).willReturn(Optional.of(member(MEMBER_ID, "MEMBER")));

        /* when */
        service.removeMember(CALENDAR_ID, MEMBER_ID, MEMBER_ID);

        /* then */
        verify(memberRepository).deleteByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID);
        verify(eventAssigneeRepository).deleteAllByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID);
        verify(recurrenceRuleAssigneeRepository).deleteAllByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID);
    }

    @Test
    @DisplayName("방장이 강퇴해도 강퇴된 멤버가 담당자에서 빠진다")
    void ownerKickRemovesAssignees() {
        /* given */
        given(memberRepository.findByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID)).willReturn(Optional.of(member(MEMBER_ID, "MEMBER")));
        given(memberRepository.findByCalendarIdAndUserId(CALENDAR_ID, OWNER_ID)).willReturn(Optional.of(member(OWNER_ID, "OWNER")));

        /* when */
        service.removeMember(CALENDAR_ID, MEMBER_ID, OWNER_ID);

        /* then */
        verify(eventAssigneeRepository).deleteAllByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID);
        verify(recurrenceRuleAssigneeRepository).deleteAllByCalendarIdAndUserId(CALENDAR_ID, MEMBER_ID);
    }

    @Test
    @DisplayName("방장은 나갈 수 없고, 이때 담당자도 건드리지 않는다")
    void ownerCannotLeave() {
        /* given */
        given(memberRepository.findByCalendarIdAndUserId(CALENDAR_ID, OWNER_ID)).willReturn(Optional.of(member(OWNER_ID, "OWNER")));

        /* when, then */
        assertThatThrownBy(() -> service.removeMember(CALENDAR_ID, OWNER_ID, OWNER_ID)).isInstanceOf(ZemnnniException.class);
        verify(eventAssigneeRepository, never()).deleteAllByCalendarIdAndUserId(anyString(), anyString());
        verify(recurrenceRuleAssigneeRepository, never()).deleteAllByCalendarIdAndUserId(anyString(), anyString());
    }

    private static PlanCalendarMember member(final String userId, final String role) {
        return PlanCalendarMember.builder().id("m-" + userId).calendarId(CALENDAR_ID).userId(userId).memberRole(role).build();
    }
}
