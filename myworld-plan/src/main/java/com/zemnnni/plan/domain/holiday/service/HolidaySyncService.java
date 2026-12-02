/* ==========================================================================
   [myworld-plan] 공공데이터포탈 특일 정보 동기화 비즈니스 로직 처리 클래스 (HolidaySyncService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.holiday.service;

import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.holiday.constants.HolidaySourceType;
import com.zemnnni.plan.domain.holiday.entity.PlanHoliday;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.global.integration.datagokr.SpecialDayApiClient;
import com.zemnnni.plan.global.integration.datagokr.SpecialDayItem;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDate;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;

@Slf4j
@Service
public class HolidaySyncService {


    private final SpecialDayApiClient specialDayApiClient;
    private final PlanHolidayRepository holidayRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public HolidaySyncService(SpecialDayApiClient specialDayApiClient, PlanHolidayRepository holidayRepository) {
        this.specialDayApiClient = specialDayApiClient;
        this.holidayRepository = holidayRepository;
    }

    /* 지정 연도의 공휴일/국경일/기념일 특일 정보를 조회해 upsert 한다 */
    @Transactional
    public void syncYear(final int year) {
        for (HolidaySourceType sourceType : HolidaySourceType.values()) {
            var items = specialDayApiClient.fetch(sourceType, year);
            log.info("[HolidaySyncService] 특일 정보 조회 완료 - sourceType: {}, year: {}, {}건",
                    sourceType, year, items.size());
            for (SpecialDayItem item : items) {
                upsert(sourceType, item);
            }
        }
    }

    private void upsert(final HolidaySourceType sourceType, final SpecialDayItem item) {
        try {
            final LocalDate locdate = parseLocdate(item.locdate());
            if (locdate == null || item.dateName() == null || item.dateName().isBlank()) {
                return;
            }
            final String isHoliday = YnUtils.isY(item.isHoliday()) ? YnUtils.Y : YnUtils.N;

            final PlanHoliday existing = holidayRepository
                    .findByLocdateAndSourceTypeAndDateName(locdate, sourceType.name(), item.dateName())
                    .orElse(null);

            if (existing != null) {
                if (!isHoliday.equals(existing.getIsHoliday())) {
                    existing.setIsHoliday(isHoliday);
                    holidayRepository.save(existing);
                }
                return;
            }

            final PlanHoliday holiday = PlanHoliday.builder()
                    .id(UlidUtils.generate())
                    .locdate(locdate)
                    .dateName(item.dateName())
                    .sourceType(sourceType.name())
                    .isHoliday(isHoliday)
                    .useYn(YnUtils.Y)
                    .build();
            holidayRepository.save(holiday);
        } catch (Exception e) {
            /* 개별 실패가 나머지 항목 저장을 막지 않도록 격리 */
            log.error("[HolidaySyncService] 특일 정보 저장 실패 - sourceType: {}, item: {}", sourceType, item, e);
        }
    }

    private LocalDate parseLocdate(final String yyyymmdd) {
        if (yyyymmdd == null || yyyymmdd.length() != 8) {
            return null;
        }
        try {
            return LocalDate.parse(yyyymmdd, DateTimeFormatter.BASIC_ISO_DATE);
        } catch (DateTimeParseException e) {
            return null;
        }
    }
}
