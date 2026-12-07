package com.zemnnni.plan.domain.calendar;

import com.zemnnni.plan.domain.calendar.entity.PlanCalendar;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarRepository;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceExclusionRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleRepository;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.global.integration.auth.MemberDisplayNameResolver;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : CalendarServiceReleaseTest
 * @작성일 : 2026-12-07
 * @설명 : 탈퇴한 회원을 캘린더에서 뺄 때 주인 이전(가장 먼저 들어온 멤버), 혼자 쓰던 캘린더 삭제, 멤버 캘린더 나가기를 검증 (DM-1)
 */
@ExtendWith(MockitoExtension.class)
class CalendarServiceReleaseTest {

    private static final String LEAVER = "01hqp15leaver0000000000000";
    private static final String EARLY = "01hqp15early00000000000000";
    private static final String LATE = "01hqp15late000000000000000";
    private static final String SHARED = "01hqp15shared0000000000000";
    private static final String SOLO = "01hqp15solo000000000000000";
    private static final String OTHERS = "01hqp15others0000000000000";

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
    }

    @Test
    @DisplayName("주인인 공유 캘린더는 가장 먼저 들어온 멤버에게 넘기고 탈퇴 회원은 빠진다")
    void transfersOwnershipToEarliestMember() {
        PlanCalendarMember leaver = member("m1", SHARED, LEAVER, "OWNER", 1);
        PlanCalendarMember late = member("m3", SHARED, LATE, "MEMBER", 3);
        PlanCalendarMember early = member("m2", SHARED, EARLY, "MEMBER", 2);
        PlanCalendar calendar = PlanCalendar.builder().id(SHARED).ownerId(LEAVER).useYn("Y").build();
        given(memberRepository.findAllByUserId(LEAVER)).willReturn(List.of(leaver));
        given(memberRepository.findAllByCalendarId(SHARED)).willReturn(List.of(leaver, late, early));
        given(calendarRepository.findById(SHARED)).willReturn(Optional.of(calendar));

        CalendarService.CalendarRelease result = service.releaseCalendarsOf(LEAVER);

        assertThat(result.transferred()).isEqualTo(1);
        assertThat(early.getMemberRole()).isEqualTo("OWNER");
        assertThat(late.getMemberRole()).isEqualTo("MEMBER");
        assertThat(calendar.getOwnerId()).isEqualTo(EARLY);
        verify(memberRepository).deleteByCalendarIdAndUserId(SHARED, LEAVER);
        verify(eventAssigneeRepository).deleteAllByCalendarIdAndUserId(SHARED, LEAVER);
        verify(recurrenceRuleAssigneeRepository).deleteAllByCalendarIdAndUserId(SHARED, LEAVER);
        verify(calendarRepository, never()).deleteById(anyString());
    }

    @Test
    @DisplayName("혼자 쓰던 캘린더는 일정·규칙·멤버까지 모두 지운다")
    void purgesSoloCalendar() {
        PlanCalendarMember leaver = member("m1", SOLO, LEAVER, "OWNER", 1);
        given(memberRepository.findAllByUserId(LEAVER)).willReturn(List.of(leaver));
        given(memberRepository.findAllByCalendarId(SOLO)).willReturn(List.of(leaver));
        given(eventRepository.findAllByCalendarId(SOLO)).willReturn(List.of());
        given(recurrenceRuleRepository.findAllByCalendarId(SOLO)).willReturn(List.of());

        CalendarService.CalendarRelease result = service.releaseCalendarsOf(LEAVER);

        assertThat(result.purged()).isEqualTo(1);
        verify(eventRepository).deleteAllByCalendarId(SOLO);
        verify(recurrenceRuleRepository).deleteAllByCalendarId(SOLO);
        verify(memberRepository).deleteAllByCalendarId(SOLO);
        verify(calendarRepository).deleteById(SOLO);
    }

    @Test
    @DisplayName("멤버로 있던 캘린더는 나가기와 같이 멤버 행과 담당자 지정만 지운다")
    void leavesMemberCalendar() {
        given(memberRepository.findAllByUserId(LEAVER)).willReturn(List.of(member("m1", OTHERS, LEAVER, "MEMBER", 1)));

        CalendarService.CalendarRelease result = service.releaseCalendarsOf(LEAVER);

        assertThat(result.left()).isEqualTo(1);
        verify(memberRepository).deleteByCalendarIdAndUserId(OTHERS, LEAVER);
        verify(eventAssigneeRepository).deleteAllByCalendarIdAndUserId(OTHERS, LEAVER);
        verify(calendarRepository, never()).deleteById(anyString());
    }

    private static PlanCalendarMember member(String id, String calendarId, String userId, String role, int joinedDay) {
        return PlanCalendarMember.builder().id(id).calendarId(calendarId).userId(userId).memberRole(role)
                .createDt(LocalDateTime.of(2026, 1, joinedDay, 0, 0)).build();
    }
}
