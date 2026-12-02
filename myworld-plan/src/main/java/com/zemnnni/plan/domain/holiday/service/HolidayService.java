/* ==========================================================================
   [myworld-plan] 특일 정보 조회 비즈니스 로직 처리 클래스 (HolidayService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.holiday.service;

import com.zemnnni.plan.global.util.QueryRanges;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.holiday.dto.HolidayResponse;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDate;
import java.util.List;
import java.util.stream.Collectors;

@Service
@Transactional(readOnly = true)
public class HolidayService {

    private final PlanHolidayRepository holidayRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public HolidayService(PlanHolidayRepository holidayRepository) {
        this.holidayRepository = holidayRepository;
    }

    public List<HolidayResponse> getHolidaysInRange(final LocalDate from, final LocalDate to) {
        QueryRanges.check(from, to);
        return holidayRepository.findAllByLocdateBetweenAndUseYnOrderByLocdateAsc(from, to, YnUtils.Y).stream()
                .map(HolidayResponse::of)
                .collect(Collectors.toList());
    }
}
