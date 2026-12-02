package com.zemnnni.plan.domain.holiday.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.holiday.dto.HolidayResponse;
import com.zemnnni.plan.domain.holiday.service.HolidayService;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.time.LocalDate;
import java.util.List;

/* 모든 유저 공통 배경 데이터 - 개인 캘린더 소속이 아니므로 인증 불요 공개 API */
@RestController
@RequestMapping("/api/v1/plan/holidays")
public class HolidayController {

    private final HolidayService holidayService;

    public HolidayController(HolidayService holidayService) {
        this.holidayService = holidayService;
    }

    @GetMapping
    public ApiResponse<List<HolidayResponse>> getHolidays(
            @RequestParam("from") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate from,
            @RequestParam("to") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) final LocalDate to) {
        return ApiResponse.success(holidayService.getHolidaysInRange(from, to));
    }
}
