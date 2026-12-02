/**
 * @작성자 : jaemin.shin
 * @파일명 : HolidayConfig
 * @작성일 : 2026-07-20
 * @설명 : 공공데이터포탈 특일 정보 동기화 스케줄러 빈 등록 (myworld-plan 최초 @EnableScheduling 도입)
 */
package com.zemnnni.plan.global.config;

import com.zemnnni.plan.domain.event.service.EventService;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.domain.holiday.service.HolidaySyncScheduler;
import com.zemnnni.plan.domain.holiday.service.HolidaySyncService;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.scheduling.annotation.EnableScheduling;

@Configuration
@EnableScheduling
public class HolidayConfig {

    @Bean
    public HolidaySyncScheduler holidaySyncScheduler(HolidaySyncService holidaySyncService,
                                                       PlanHolidayRepository holidayRepository, EventService eventService) {
        return new HolidaySyncScheduler(holidaySyncService, holidayRepository, eventService);
    }
}
