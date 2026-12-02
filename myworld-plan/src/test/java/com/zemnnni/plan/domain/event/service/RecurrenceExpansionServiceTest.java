package com.zemnnni.plan.domain.event.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.InjectMocks;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.time.LocalDate;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : RecurrenceExpansionServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 반복 일정 회차 계산(주/월/연, 말일·윤년 클램프, 종료일, 오래된 기준일)과 주말·공휴일 회피, 요청 검증 (B-1 ①)
 */
@ExtendWith(MockitoExtension.class)
class RecurrenceExpansionServiceTest {

    @Mock
    private PlanHolidayRepository holidayRepository;

    @InjectMocks
    private RecurrenceExpansionService service;

    private static PlanRecurrenceRule.PlanRecurrenceRuleBuilder<?, ?> rule(final String type, final LocalDate anchor) {
        return PlanRecurrenceRule.builder().id("rule").calendarId("cal").title("반복").recurrenceType(type).anchorDate(anchor);
    }

    private static LocalDate d(final String iso) {
        return LocalDate.parse(iso);
    }

    @Nested
    @DisplayName("매주")
    class Weekly {

        @Test
        @DisplayName("지정한 요일(월·수)만 구간 안에서 날짜순으로 나온다")
        void selectedWeekdays() {
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-01")).weekdays("1,3").build();

            List<LocalDate> dates = service.occurrenceDates(r, d("2026-10-05"), d("2026-10-18"));

            assertThat(dates).containsExactly(d("2026-10-05"), d("2026-10-07"), d("2026-10-12"), d("2026-10-14"));
        }

        @Test
        @DisplayName("요일을 지정하지 않으면 기준일의 요일로 반복하고, 기준일 이전 구간은 제외된다")
        void defaultsToAnchorWeekday() {
            /* 2026-10-08은 목요일 */
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-08")).build();

            List<LocalDate> dates = service.occurrenceDates(r, d("2026-10-01"), d("2026-10-22"));

            assertThat(dates).containsExactly(d("2026-10-08"), d("2026-10-15"), d("2026-10-22"));
        }

        @Test
        @DisplayName("종료일이 있으면 종료일(포함)까지만 나온다")
        void stopsAtUntilDate() {
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-08")).untilDate(d("2026-10-15")).build();

            assertThat(service.occurrenceDates(r, d("2026-10-01"), d("2026-10-31")))
                    .containsExactly(d("2026-10-08"), d("2026-10-15"));
        }

        @Test
        @DisplayName("구간이 기준일보다 앞서 끝나면 빈 목록이다")
        void rangeBeforeAnchorIsEmpty() {
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-08")).build();

            assertThat(service.occurrenceDates(r, d("2026-09-01"), d("2026-09-30"))).isEmpty();
        }
    }

    @Nested
    @DisplayName("매월")
    class Monthly {

        @Test
        @DisplayName("31일 기준 매월 반복은 짧은 달에서 말일로 당겨지고, 다음 달에는 다시 31일이다")
        void clampsToMonthEnd() {
            PlanRecurrenceRule r = rule("MONTHLY", d("2026-01-31")).build();

            assertThat(service.occurrenceDates(r, d("2026-02-01"), d("2026-04-30")))
                    .containsExactly(d("2026-02-28"), d("2026-03-31"), d("2026-04-30"));
        }

        @Test
        @DisplayName("기준일이 오래돼도(26년 전) 구간 안의 회차만 정확히 계산한다")
        void oldAnchorStillExact() {
            PlanRecurrenceRule r = rule("MONTHLY", d("2000-01-15")).build();

            assertThat(service.occurrenceDates(r, d("2026-10-01"), d("2026-12-31")))
                    .containsExactly(d("2026-10-15"), d("2026-11-15"), d("2026-12-15"));
        }

        @Test
        @DisplayName("둘째 주 화요일 반복")
        void nthWeekday() {
            PlanRecurrenceRule r = rule("MONTHLY", d("2026-10-13")).monthlyMode("NTH_WEEKDAY").weekOfMonth(2).dayOfWeek(2).build();

            assertThat(service.occurrenceDates(r, d("2026-10-01"), d("2026-12-31")))
                    .containsExactly(d("2026-10-13"), d("2026-11-10"), d("2026-12-08"));
        }

        @Test
        @DisplayName("마지막 주 금요일 반복(weekOfMonth = -1)")
        void lastWeekday() {
            PlanRecurrenceRule r = rule("MONTHLY", d("2026-10-30")).monthlyMode("NTH_WEEKDAY").weekOfMonth(-1).dayOfWeek(5).build();

            assertThat(service.occurrenceDates(r, d("2026-10-01"), d("2026-12-31")))
                    .containsExactly(d("2026-10-30"), d("2026-11-27"), d("2026-12-25"));
        }
    }

    @Nested
    @DisplayName("매년")
    class Yearly {

        @Test
        @DisplayName("2월 29일 기준 매년 반복은 평년에 2월 28일, 윤년에 2월 29일이다")
        void leapDayClamp() {
            PlanRecurrenceRule r = rule("YEARLY", d("2024-02-29")).build();

            assertThat(service.occurrenceDates(r, d("2025-01-01"), d("2028-12-31")))
                    .containsExactly(d("2025-02-28"), d("2026-02-28"), d("2027-02-28"), d("2028-02-29"));
        }
    }

    @Nested
    @DisplayName("주말·공휴일 회피")
    class Avoidance {

        @Test
        @DisplayName("회피 옵션이 없으면 날짜 그대로다")
        void noAvoidance() {
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-10")).build();

            assertThat(service.applyAvoidance(d("2026-10-10"), r)).isEqualTo(d("2026-10-10"));
        }

        @Test
        @DisplayName("토요일 회차는 AFTER면 월요일, BEFORE면 금요일로 옮긴다")
        void weekendShift() {
            PlanRecurrenceRule after = rule("WEEKLY", d("2026-10-10")).avoidWeekendYn("Y").adjustDirection("AFTER").build();
            PlanRecurrenceRule before = rule("WEEKLY", d("2026-10-10")).avoidWeekendYn("Y").adjustDirection("BEFORE").build();

            assertThat(service.applyAvoidance(d("2026-10-10"), after)).isEqualTo(d("2026-10-12"));
            assertThat(service.applyAvoidance(d("2026-10-10"), before)).isEqualTo(d("2026-10-09"));
        }

        @Test
        @DisplayName("공휴일 회피: 월요일이 공휴일이면 AFTER로 화요일이 된다")
        void holidayShift() {
            PlanRecurrenceRule r = rule("WEEKLY", d("2026-10-05")).avoidHolidayYn("Y").adjustDirection("AFTER").build();
            given(holidayRepository.existsByLocdateAndIsHolidayAndUseYn(any(LocalDate.class), eq("Y"), eq("Y"))).willReturn(false);
            given(holidayRepository.existsByLocdateAndIsHolidayAndUseYn(eq(d("2026-10-05")), eq("Y"), eq("Y"))).willReturn(true);

            assertThat(service.applyAvoidance(d("2026-10-05"), r)).isEqualTo(d("2026-10-06"));
        }
    }

    @Nested
    @DisplayName("요청 검증")
    class Validation {

        @Test
        @DisplayName("요일 값은 0~6만 허용한다")
        void weekdayRange() {
            assertThatThrownBy(() -> service.validateWeekdays(List.of(1, 7)))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode())
                    .isEqualTo(PlanErrorCode.DAY_OF_WEEK_INVALID);
        }

        @Test
        @DisplayName("몇째 주는 1~4 또는 -1만 허용한다")
        void weekOfMonthRange() {
            assertThatThrownBy(() -> service.validateNthWeekday(5, 1))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode())
                    .isEqualTo(PlanErrorCode.WEEK_OF_MONTH_INVALID);
        }

        @Test
        @DisplayName("반복 유형이 아니면 거부한다")
        void recurrenceType() {
            assertThatThrownBy(() -> service.parseRecurrenceType("DAILY"))
                    .isInstanceOf(ZemnnniException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode())
                    .isEqualTo(PlanErrorCode.RECURRENCE_TYPE_INVALID);
        }
    }
}
