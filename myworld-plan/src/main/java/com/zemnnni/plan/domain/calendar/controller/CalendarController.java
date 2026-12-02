package com.zemnnni.plan.domain.calendar.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.calendar.dto.CalendarCreateRequest;
import com.zemnnni.plan.domain.calendar.dto.CalendarMemberResponse;
import com.zemnnni.plan.domain.calendar.dto.CalendarResponse;
import com.zemnnni.plan.domain.calendar.dto.CalendarUpdateRequest;
import com.zemnnni.plan.domain.calendar.dto.JoinCalendarRequest;
import com.zemnnni.plan.domain.calendar.dto.NicknameUpdateRequest;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/calendars")
public class CalendarController {

    private final CalendarService calendarService;

    public CalendarController(CalendarService calendarService) {
        this.calendarService = calendarService;
    }

    @PostMapping
    public ApiResponse<CalendarResponse> createCalendar(
            @RequestBody final CalendarCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.createCalendar(request, authUser.getId()));
    }

    @GetMapping
    public ApiResponse<List<CalendarResponse>> getMyCalendars(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.getMyCalendars(authUser.getId()));
    }

    @GetMapping("/{id}")
    public ApiResponse<CalendarResponse> getCalendar(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.getCalendar(id, authUser.getId()));
    }

    @PutMapping("/{id}")
    public ApiResponse<CalendarResponse> updateCalendar(
            @PathVariable("id") final String id,
            @RequestBody final CalendarUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.updateCalendar(id, request, authUser.getId()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> deleteCalendar(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        calendarService.deleteCalendar(id, authUser.getId());
        return ApiResponse.success(null);
    }

    @PostMapping("/join")
    public ApiResponse<CalendarResponse> joinByInviteCode(
            @RequestBody final JoinCalendarRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.joinByInviteCode(request.getInviteCode(), authUser.getId()));
    }

    @DeleteMapping("/{id}/members/{userId}")
    public ApiResponse<Void> removeMember(
            @PathVariable("id") final String id,
            @PathVariable("userId") final String userId,
            @AuthenticationPrincipal final AuthUser authUser) {
        calendarService.removeMember(id, userId, authUser.getId());
        return ApiResponse.success(null);
    }

    @PutMapping("/{id}/nickname")
    public ApiResponse<CalendarMemberResponse> updateMyNickname(
            @PathVariable("id") final String id,
            @RequestBody final NicknameUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.updateMyNickname(id, request.getNickname(), authUser.getId()));
    }

    @PostMapping("/{id}/invite-code/regenerate")
    public ApiResponse<CalendarResponse> regenerateInviteCode(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(calendarService.regenerateInviteCode(id, authUser.getId()));
    }
}
