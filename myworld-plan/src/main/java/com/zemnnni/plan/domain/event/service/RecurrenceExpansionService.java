/* ==========================================================================
   [myworld-plan] 반복 규칙 순수 날짜 계산 전담 클래스 (RecurrenceExpansionService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.event.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.event.constants.MonthlyRecurrenceMode;
import com.zemnnni.plan.domain.event.constants.RecurrenceAdjustDirection;
import com.zemnnni.plan.domain.event.constants.RecurrenceType;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import org.springframework.stereotype.Service;

import java.time.DayOfWeek;
import java.time.LocalDate;
import java.time.YearMonth;
import java.time.temporal.ChronoUnit;
import java.time.temporal.TemporalAdjusters;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.stream.Collectors;

/**
 * 반복 규칙(PlanRecurrenceRule)의 회차 날짜를 계산하는 순수 로직 전담 서비스.
 *
 * 등록 시점에 전체 회차를 미리 만들지 않고, 조회 구간([from, to])에 겹치는 회차만 그때그때 계산한다.
 * 핵심 불변조건: 계산 비용은 규칙이 얼마나 오래됐는지(anchor로부터 얼마나 지났는지)와 무관하게
 * 항상 구간 크기에만 비례해야 한다 - anchor부터 순차로 세는 루프를 절대 쓰지 않고, 구간에서 바로
 * 시작 인덱스/날짜를 계산한다.
 */
@Service
public class RecurrenceExpansionService {

    /* 정상 사용에서는 절대 도달하지 않는 방어적 반복 상한 - 잘못된 규칙 데이터로 인한 무한루프만 방지 */
    private static final int MAX_ITERATIONS_GUARD = 400;
    /* 주말/공휴일 회피 이동 시 최대 탐색 일수 - 연속 휴일 극단 케이스에서 무한루프 방지 */
    private static final int MAX_ADJUST_STEPS = 14;

    private final PlanHolidayRepository holidayRepository;

    public RecurrenceExpansionService(PlanHolidayRepository holidayRepository) {
        this.holidayRepository = holidayRepository;
    }

    /** 규칙의 패턴 상 [from, to] 구간에 겹치는 회차 날짜(회피 적용 전 원본 슬롯 날짜) 목록. */
    public List<LocalDate> occurrenceDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final LocalDate effectiveFrom = maxDate(rule.getAnchorDate(), from);
        final LocalDate effectiveTo = rule.getUntilDate() == null ? to : minDate(rule.getUntilDate(), to);
        if (effectiveFrom.isAfter(effectiveTo)) {
            return List.of();
        }

        final RecurrenceType type = RecurrenceType.valueOf(rule.getRecurrenceType());
        return switch (type) {
            case WEEKLY -> weeklyDates(rule, effectiveFrom, effectiveTo);
            case MONTHLY -> monthlyDates(rule, effectiveFrom, effectiveTo);
            case YEARLY -> yearlyDates(rule, effectiveFrom, effectiveTo);
        };
    }

    /* 구간 시작점에서 바로 해당 요일의 첫 날짜를 찾아 +7일씩만 순회 - anchor 나이와 무관하게 O(구간/7) */
    private List<LocalDate> weeklyDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final List<Integer> weekdays = parseWeekdaysOrAnchorDefault(rule.getWeekdays(), rule.getAnchorDate());
        final Set<LocalDate> dates = new TreeSet<>();
        for (Integer weekday : weekdays) {
            final DayOfWeek dow = toDayOfWeek(weekday);
            LocalDate candidate = from.with(TemporalAdjusters.nextOrSame(dow));
            for (int i = 0; i <= MAX_ITERATIONS_GUARD && !candidate.isAfter(to); i++) {
                dates.add(candidate);
                candidate = candidate.plusWeeks(1);
            }
        }
        return new ArrayList<>(dates);
    }

    private List<LocalDate> monthlyDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final MonthlyRecurrenceMode mode = parseMonthlyModeOrDefault(rule.getMonthlyMode());
        if (mode == MonthlyRecurrenceMode.NTH_WEEKDAY) {
            return monthlyNthWeekdayDates(rule, from, to);
        }
        return monthlyDayOfMonthDates(rule, from, to);
    }

    /* anchor로부터 "몇 번째 달"인지 ChronoUnit.MONTHS로 한 번에 계산해 시작 인덱스를 구한 뒤,
       그 지점부터 구간 끝까지만 plusMonths - anchor가 3년 전이든 방금이든 순회 횟수는 항상 "구간이 걸치는 달 수" 수준 */
    private List<LocalDate> monthlyDayOfMonthDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final LocalDate anchor = rule.getAnchorDate();
        final YearMonth anchorYm = YearMonth.from(anchor);
        final YearMonth fromYm = YearMonth.from(from);
        final long monthsBetween = anchorYm.until(fromYm, ChronoUnit.MONTHS);
        /* -1: 말일 클램프(예: 1/31 매월 -> 2/28) 때문에 경계에서 밀릴 수 있는 여유분 */
        final int startIndex = (int) Math.max(0, monthsBetween - 1);

        final List<LocalDate> dates = new ArrayList<>();
        for (int i = startIndex; i <= startIndex + MAX_ITERATIONS_GUARD; i++) {
            final LocalDate candidate = anchor.plusMonths(i);
            if (candidate.isAfter(to)) {
                break;
            }
            if (!candidate.isBefore(from)) {
                dates.add(candidate);
            }
        }
        return dates;
    }

    /* anchor와 무관하게 구간이 걸치는 YearMonth만 직접 순회(보통 2~4개) */
    private List<LocalDate> monthlyNthWeekdayDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final DayOfWeek dow = toDayOfWeek(rule.getDayOfWeek());
        final int weekOfMonth = rule.getWeekOfMonth();
        final List<LocalDate> dates = new ArrayList<>();
        final YearMonth toYm = YearMonth.from(to);
        YearMonth ym = YearMonth.from(from);
        for (int i = 0; i <= MAX_ITERATIONS_GUARD && !ym.isAfter(toYm); i++, ym = ym.plusMonths(1)) {
            final LocalDate candidate = nthWeekdayOfMonth(ym, dow, weekOfMonth);
            if (candidate == null || candidate.isBefore(from) || candidate.isAfter(to)) {
                continue;
            }
            dates.add(candidate);
        }
        return dates;
    }

    /* 구간이 걸치는 연도(보통 1~2개)만 계산 - 윤년 2/29 anchor는 그 해에 없는 연도에서 2/28로 클램프 */
    private List<LocalDate> yearlyDates(final PlanRecurrenceRule rule, final LocalDate from, final LocalDate to) {
        final LocalDate anchor = rule.getAnchorDate();
        final List<LocalDate> dates = new ArrayList<>();
        for (int year = from.getYear(); year <= to.getYear(); year++) {
            if (year < anchor.getYear()) {
                continue;
            }
            final LocalDate candidate = withYearClamped(anchor, year);
            if (candidate.isBefore(from) || candidate.isAfter(to)) {
                continue;
            }
            dates.add(candidate);
        }
        return dates;
    }

    private LocalDate withYearClamped(final LocalDate anchor, final int year) {
        final int maxDay = YearMonth.of(year, anchor.getMonthValue()).lengthOfMonth();
        return LocalDate.of(year, anchor.getMonthValue(), Math.min(anchor.getDayOfMonth(), maxDay));
    }

    /* weekOfMonth == -1이면 그 달의 마지막 해당 요일, 1~4면 n번째 해당 요일 - 그 달에 n번째 회차가 없으면 null */
    private LocalDate nthWeekdayOfMonth(final YearMonth yearMonth, final DayOfWeek dayOfWeek, final int weekOfMonth) {
        if (weekOfMonth == -1) {
            LocalDate date = yearMonth.atEndOfMonth();
            while (date.getDayOfWeek() != dayOfWeek) {
                date = date.minusDays(1);
            }
            return date;
        }
        final LocalDate date = yearMonth.atDay(1).with(TemporalAdjusters.nextOrSame(dayOfWeek)).plusWeeks(weekOfMonth - 1L);
        return date.getMonth() == yearMonth.getMonth() ? date : null;
    }

    /** 주말/공휴일 회피 적용 - 조회 시점에 항상 최신 공휴일 데이터로 계산하므로 별도 재동기화 배치가 필요 없다. */
    public LocalDate applyAvoidance(final LocalDate date, final PlanRecurrenceRule rule) {
        final boolean avoidWeekend = YnUtils.isY(rule.getAvoidWeekendYn());
        final boolean avoidHoliday = YnUtils.isY(rule.getAvoidHolidayYn());
        if (!avoidWeekend && !avoidHoliday) {
            return date;
        }
        final RecurrenceAdjustDirection direction = RecurrenceAdjustDirection.valueOf(rule.getAdjustDirection());
        LocalDate adjusted = date;
        int steps = 0;
        while (needsAvoidance(adjusted, avoidWeekend, avoidHoliday) && steps++ < MAX_ADJUST_STEPS) {
            adjusted = direction == RecurrenceAdjustDirection.BEFORE ? adjusted.minusDays(1) : adjusted.plusDays(1);
        }
        return adjusted;
    }

    private boolean needsAvoidance(final LocalDate date, final boolean avoidWeekend, final boolean avoidHoliday) {
        if (avoidWeekend) {
            final DayOfWeek dow = date.getDayOfWeek();
            if (dow == DayOfWeek.SATURDAY || dow == DayOfWeek.SUNDAY) {
                return true;
            }
        }
        return avoidHoliday && holidayRepository.existsByLocdateAndIsHolidayAndUseYn(date, YnUtils.Y, YnUtils.Y);
    }

    /* ── 요일 CSV 인코딩("0,2,4") ── */

    public String weekdaysToCsv(final List<Integer> weekdays) {
        return weekdays.stream().map(String::valueOf).collect(Collectors.joining(","));
    }

    private List<Integer> parseWeekdaysOrAnchorDefault(final String csv, final LocalDate anchor) {
        if (csv == null || csv.isBlank()) {
            return List.of(toWeekdayIndex(anchor.getDayOfWeek()));
        }
        return Arrays.stream(csv.split(","))
                .map(String::trim)
                .filter(s -> !s.isEmpty())
                .map(Integer::parseInt)
                .toList();
    }

    /* 0(일)~6(토) <-> java.time.DayOfWeek(월=1~일=7) 상호 변환 - API/DTO는 0~6 인덱스를 그대로 사용 */
    public DayOfWeek toDayOfWeek(final int weekday) {
        return DayOfWeek.of(weekday == 0 ? 7 : weekday);
    }

    public int toWeekdayIndex(final DayOfWeek dayOfWeek) {
        return dayOfWeek.getValue() % 7;
    }

    private LocalDate maxDate(final LocalDate a, final LocalDate b) {
        return a.isAfter(b) ? a : b;
    }

    private LocalDate minDate(final LocalDate a, final LocalDate b) {
        return a.isBefore(b) ? a : b;
    }

    /* ── 요청 파싱/검증 (규칙 생성 시 사용) ── */

    public RecurrenceType parseRecurrenceType(final String value) {
        try {
            return RecurrenceType.valueOf(value);
        } catch (Exception e) {
            throw new ZemnnniException(PlanErrorCode.RECURRENCE_TYPE_INVALID);
        }
    }

    public MonthlyRecurrenceMode parseMonthlyModeOrDefault(final String value) {
        if (value == null || value.isBlank()) {
            return MonthlyRecurrenceMode.DAY_OF_MONTH;
        }
        try {
            return MonthlyRecurrenceMode.valueOf(value);
        } catch (Exception e) {
            throw new ZemnnniException(PlanErrorCode.MONTHLY_MODE_INVALID);
        }
    }

    public RecurrenceAdjustDirection parseAdjustDirection(final String value) {
        try {
            return RecurrenceAdjustDirection.valueOf(value);
        } catch (Exception e) {
            throw new ZemnnniException(PlanErrorCode.ADJUST_DIRECTION_REQUIRED);
        }
    }

    public void validateWeekdays(final List<Integer> weekdays) {
        if (weekdays == null) {
            return;
        }
        for (Integer weekday : weekdays) {
            if (weekday == null || weekday < 0 || weekday > 6) {
                throw new ZemnnniException(PlanErrorCode.DAY_OF_WEEK_INVALID);
            }
        }
    }

    public void validateNthWeekday(final Integer weekOfMonth, final Integer dayOfWeek) {
        final boolean validWeek = weekOfMonth != null && (weekOfMonth == -1 || (weekOfMonth >= 1 && weekOfMonth <= 4));
        if (!validWeek) {
            throw new ZemnnniException(PlanErrorCode.WEEK_OF_MONTH_INVALID);
        }
        if (dayOfWeek == null || dayOfWeek < 0 || dayOfWeek > 6) {
            throw new ZemnnniException(PlanErrorCode.DAY_OF_WEEK_REQUIRED);
        }
    }
}
