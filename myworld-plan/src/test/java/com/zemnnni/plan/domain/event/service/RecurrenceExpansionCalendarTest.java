/* ==========================================================================
   [myworld-plan] 반복 규칙 날짜 계산 단위 테스트 (RecurrenceExpansionCalendarTest.java)
   기대값은 구현과 별도로 달력에서 직접 확인한 날짜다.
   ========================================================================== */

package com.zemnnni.plan.domain.event.service;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import com.zemnnni.common.exception.ZemnnniException;

import java.time.LocalDate;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

@ExtendWith(MockitoExtension.class)
class RecurrenceExpansionCalendarTest {

    @Mock
    private PlanHolidayRepository holidayRepository;

    @InjectMocks
    private RecurrenceExpansionService service;

    private static LocalDate d(int y, int m, int day) {
        return LocalDate.of(y, m, day);
    }

    private static PlanRecurrenceRule.PlanRecurrenceRuleBuilder<?, ?> rule(String type, LocalDate anchor) {
        return PlanRecurrenceRule.builder().recurrenceType(type).anchorDate(anchor);
    }

    @Test
    @DisplayName("매주: 지정한 요일들만, 날짜순으로")
    void weeklyOnGivenWeekdays() {
        PlanRecurrenceRule r = rule("WEEKLY", d(2026, 12, 1)).weekdays("1,3").build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2026, 12, 1), d(2026, 12, 14));

        assertEquals(List.of(d(2026, 12, 2), d(2026, 12, 7), d(2026, 12, 9), d(2026, 12, 14)), dates);
    }

    @Test
    @DisplayName("요일 0은 일요일, 6은 토요일")
    void sundayIsZero() {
        PlanRecurrenceRule weekend = rule("WEEKLY", d(2026, 12, 1)).weekdays("0,6").build();
        PlanRecurrenceRule firstSunday = rule("MONTHLY", d(2027, 1, 3)).monthlyMode("NTH_WEEKDAY").weekOfMonth(1).dayOfWeek(0).build();

        assertEquals(List.of(d(2026, 12, 5), d(2026, 12, 6), d(2026, 12, 12), d(2026, 12, 13)),
                service.occurrenceDates(weekend, d(2026, 12, 1), d(2026, 12, 13)));
        assertEquals(List.of(d(2027, 1, 3), d(2027, 2, 7)), service.occurrenceDates(firstSunday, d(2027, 1, 1), d(2027, 2, 28)));
    }

    @Test
    @DisplayName("매주: 요일이 비어 있으면 첫 회차의 요일")
    void weeklyDefaultsToAnchorWeekday() {
        PlanRecurrenceRule r = rule("WEEKLY", d(2026, 12, 1)).weekdays(" ").build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2026, 11, 1), d(2026, 12, 20));

        assertEquals(List.of(d(2026, 12, 1), d(2026, 12, 8), d(2026, 12, 15)), dates);
    }

    @Test
    @DisplayName("매주: 26년 전에 시작한 규칙도 조회 구간만 계산한다")
    void weeklyOldAnchorStaysCorrect() {
        PlanRecurrenceRule r = rule("WEEKLY", d(2000, 1, 4)).build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2026, 12, 1), d(2026, 12, 14));

        assertEquals(List.of(d(2026, 12, 1), d(2026, 12, 8)), dates);
    }

    @Test
    @DisplayName("매월 같은 날: 31일 규칙은 짧은 달에 말일로 맞추고 다음 달에 31일로 돌아온다")
    void monthlyClampsToMonthEnd() {
        PlanRecurrenceRule r = rule("MONTHLY", d(2026, 1, 31)).build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2026, 2, 1), d(2026, 4, 30));

        assertEquals(List.of(d(2026, 2, 28), d(2026, 3, 31), d(2026, 4, 30)), dates);
    }

    @Test
    @DisplayName("매월 n번째 요일: 둘째 화요일")
    void monthlySecondTuesday() {
        PlanRecurrenceRule r = rule("MONTHLY", d(2027, 1, 12)).monthlyMode("NTH_WEEKDAY").weekOfMonth(2).dayOfWeek(2).build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2027, 1, 1), d(2027, 3, 31));

        assertEquals(List.of(d(2027, 1, 12), d(2027, 2, 9), d(2027, 3, 9)), dates);
    }

    @Test
    @DisplayName("매월 마지막 요일: 마지막 금요일")
    void monthlyLastFriday() {
        PlanRecurrenceRule r = rule("MONTHLY", d(2027, 1, 29)).monthlyMode("NTH_WEEKDAY").weekOfMonth(-1).dayOfWeek(5).build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2027, 1, 1), d(2027, 3, 31));

        assertEquals(List.of(d(2027, 1, 29), d(2027, 2, 26), d(2027, 3, 26)), dates);
    }

    @Test
    @DisplayName("매년: 2월 29일 규칙은 평년에 2월 28일, 윤년에 2월 29일")
    void yearlyLeapDay() {
        PlanRecurrenceRule r = rule("YEARLY", d(2024, 2, 29)).build();

        List<LocalDate> dates = service.occurrenceDates(r, d(2023, 1, 1), d(2028, 12, 31));

        assertEquals(List.of(d(2024, 2, 29), d(2025, 2, 28), d(2026, 2, 28), d(2027, 2, 28), d(2028, 2, 29)), dates);
    }

    @Test
    @DisplayName("종료일 이후와 첫 회차 이전은 나오지 않는다")
    void respectsAnchorAndUntil() {
        PlanRecurrenceRule r = rule("WEEKLY", d(2026, 12, 8)).untilDate(d(2026, 12, 22)).build();

        assertEquals(List.of(d(2026, 12, 8), d(2026, 12, 15), d(2026, 12, 22)),
                service.occurrenceDates(r, d(2026, 11, 1), d(2027, 1, 31)));
        assertTrue(service.occurrenceDates(r, d(2027, 1, 1), d(2027, 1, 31)).isEmpty());
    }

    @Test
    @DisplayName("주말 회피: 토요일은 뒤로면 월요일, 앞으로면 금요일")
    void avoidWeekend() {
        PlanRecurrenceRule after = rule("WEEKLY", d(2026, 12, 5)).avoidWeekendYn("Y").avoidHolidayYn("N").adjustDirection("AFTER").build();
        PlanRecurrenceRule before = rule("WEEKLY", d(2026, 12, 5)).avoidWeekendYn("Y").avoidHolidayYn("N").adjustDirection("BEFORE").build();

        assertEquals(d(2026, 12, 7), service.applyAvoidance(d(2026, 12, 5), after));
        assertEquals(d(2026, 12, 4), service.applyAvoidance(d(2026, 12, 5), before));
        verify(holidayRepository, never()).existsByLocdateAndIsHolidayAndUseYn(any(), anyString(), anyString());
    }

    @Test
    @DisplayName("공휴일 회피: 주말을 건너뛴 월요일이 공휴일이면 화요일")
    void avoidWeekendThenHoliday() {
        given(holidayRepository.existsByLocdateAndIsHolidayAndUseYn(any(), anyString(), anyString())).willReturn(false);
        given(holidayRepository.existsByLocdateAndIsHolidayAndUseYn(d(2026, 12, 7), "Y", "Y")).willReturn(true);
        PlanRecurrenceRule r = rule("WEEKLY", d(2026, 12, 5)).avoidWeekendYn("Y").avoidHolidayYn("Y").adjustDirection("AFTER").build();

        assertEquals(d(2026, 12, 8), service.applyAvoidance(d(2026, 12, 5), r));
    }

    @Test
    @DisplayName("회피 설정이 없으면 날짜를 그대로 두고 공휴일을 조회하지 않는다")
    void noAvoidance() {
        PlanRecurrenceRule r = rule("WEEKLY", d(2026, 12, 5)).avoidWeekendYn("N").avoidHolidayYn("N").build();

        assertEquals(d(2026, 12, 5), service.applyAvoidance(d(2026, 12, 5), r));
        verify(holidayRepository, never()).existsByLocdateAndIsHolidayAndUseYn(any(), anyString(), anyString());
    }

    @Test
    @DisplayName("잘못된 요청 값은 400")
    void rejectsInvalidInput() {
        assertThrows(ZemnnniException.class, () -> service.parseRecurrenceType("DAILY"));
        assertThrows(ZemnnniException.class, () -> service.validateWeekdays(List.of(0, 7)));
        assertThrows(ZemnnniException.class, () -> service.validateNthWeekday(5, 1));
        assertThrows(ZemnnniException.class, () -> service.validateNthWeekday(-1, null));
    }
}
