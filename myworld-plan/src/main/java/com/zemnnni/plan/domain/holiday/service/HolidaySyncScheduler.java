package com.zemnnni.plan.domain.holiday.service;

import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.event.service.EventService;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.event.EventListener;
import org.springframework.scheduling.annotation.Scheduled;

import java.time.LocalDate;
import java.time.Year;
import java.util.HashSet;
import java.util.Set;

/**
 * [HolidaySyncScheduler] 공공데이터포탈 특일 정보를 매시 정각마다 동기화하는 배치 스케줄러.
 * 애플리케이션 기동 직후에도 1회 즉시 동기화해, 다음 정각까지 기다리지 않고 캘린더에 데이터가 채워지도록 한다.
 * 동기화 전후로 실제 휴일(isHoliday=Y) 날짜 집합을 비교해, 바뀐 날짜가 있으면 그 날짜에 걸린
 * 주말/공휴일 회피 반복 일정만 targeted 하게 재조정한다(전체 재계산이 아니라 변경분만 확인하므로 부담이 적다).
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-20
 */
@Slf4j
public class HolidaySyncScheduler {

    private final HolidaySyncService holidaySyncService;
    private final PlanHolidayRepository holidayRepository;
    private final EventService eventService;

    public HolidaySyncScheduler(HolidaySyncService holidaySyncService, PlanHolidayRepository holidayRepository, EventService eventService) {
        this.holidaySyncService = holidaySyncService;
        this.holidayRepository  = holidayRepository;
        this.eventService       = eventService;
    }

    @EventListener(ApplicationReadyEvent.class)
    public void syncOnStartup() {
        syncCurrentAndNextYear();
    }

    /* 매시 정각 동기화 */
    @Scheduled(cron = "0 0 * * * *")
    public void syncHourly() {
        syncCurrentAndNextYear();
    }

    private void syncCurrentAndNextYear() {
        final int currentYear = Year.now().getValue();
        final LocalDate rangeFrom = LocalDate.of(currentYear, 1, 1);
        final LocalDate rangeTo = LocalDate.of(currentYear + 1, 12, 31);

        try {
            final Set<LocalDate> before = new HashSet<>(
                    holidayRepository.findDistinctHolidayDates(rangeFrom, rangeTo, YnUtils.Y, YnUtils.Y));

            holidaySyncService.syncYear(currentYear);
            /* 연말에도 다음 해 일정이 미리 보이도록 익년도 함께 동기화 */
            holidaySyncService.syncYear(currentYear + 1);
            log.info("[HolidaySyncScheduler] 특일 정보 동기화 완료 - {}년, {}년", currentYear, currentYear + 1);

            final Set<LocalDate> after = new HashSet<>(
                    holidayRepository.findDistinctHolidayDates(rangeFrom, rangeTo, YnUtils.Y, YnUtils.Y));
            final Set<LocalDate> changedDates = symmetricDifference(before, after);

            if (!changedDates.isEmpty()) {
                log.info("[HolidaySyncScheduler] 공휴일 변경 감지 - {}건: {}", changedDates.size(), changedDates);
                final int reconciled = eventService.reconcileForHolidayChanges(changedDates);
                if (reconciled > 0) {
                    log.info("[HolidaySyncScheduler] 공휴일 변경으로 반복 일정 {}건 재조정 완료", reconciled);
                }
            }
        } catch (Exception e) {
            log.error("[HolidaySyncScheduler] 특일 정보 동기화 실패", e);
        }
    }

    private Set<LocalDate> symmetricDifference(final Set<LocalDate> before, final Set<LocalDate> after) {
        final Set<LocalDate> changed = new HashSet<>(before);
        changed.addAll(after);
        final Set<LocalDate> unchanged = new HashSet<>(before);
        unchanged.retainAll(after);
        changed.removeAll(unchanged);
        return changed;
    }
}
