package com.zemnnni.plan.domain.event.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.event.dto.EventCreateRequest;
import com.zemnnni.plan.domain.event.dto.EventResponse;
import com.zemnnni.plan.domain.event.dto.EventUpdateRequest;
import com.zemnnni.plan.domain.event.dto.RecurrenceRuleCreateRequest;
import com.zemnnni.plan.domain.event.dto.RecurrenceRuleResponse;
import com.zemnnni.plan.domain.event.service.EventService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.web.bind.annotation.*;

import java.time.LocalDateTime;
import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/events")
public class EventController {

    private final EventService eventService;

    public EventController(EventService eventService) {
        this.eventService = eventService;
    }

    /* calendarId 생략 시 내가 속한 모든 캘린더의 일정을 합쳐 반환 */
    @GetMapping
    public ApiResponse<List<EventResponse>> getEvents(
            @RequestParam(value = "calendarId", required = false) final String calendarId,
            @RequestParam("from") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) final LocalDateTime from,
            @RequestParam("to") @DateTimeFormat(iso = DateTimeFormat.ISO.DATE_TIME) final LocalDateTime to,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.getEventsInRange(calendarId, authUser.getId(), from, to));
    }

    @GetMapping("/{id}")
    public ApiResponse<EventResponse> getEvent(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.getEvent(id, authUser.getId()));
    }

    @PostMapping
    public ApiResponse<EventResponse> createEvent(
            @RequestBody final EventCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.createEvent(request, authUser.getId()));
    }

    /* 반복 일정 관리 화면 - 내가 속한 모든 캘린더의 반복 규칙 목록 */
    @GetMapping("/recurrence-rules")
    public ApiResponse<List<RecurrenceRuleResponse>> getRecurrenceRules(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.getRecurrenceRules(authUser.getId()));
    }

    /* 주별/월별/연별 반복 규칙을 생성 - 회차를 미리 만들지 않고 조회 시점에 구간에 맞춰 전개한다 */
    @PostMapping("/recurrence-rules")
    public ApiResponse<RecurrenceRuleResponse> createRecurrenceRule(
            @RequestBody final RecurrenceRuleCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.createRecurrenceRule(request, authUser.getId()));
    }

    @PutMapping("/{id}")
    public ApiResponse<EventResponse> updateEvent(
            @PathVariable("id") final String id,
            @RequestBody final EventUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(eventService.updateEvent(id, request, authUser.getId()));
    }

    @DeleteMapping("/{id}")
    public ApiResponse<Void> deleteEvent(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        eventService.deleteEvent(id, authUser.getId());
        return ApiResponse.success(null);
    }

    /* [레거시] 등록 시 즉시 전개하던 방식의 반복 일정 시리즈 전체를 한 번에 삭제 */
    @DeleteMapping("/series/{recurrenceGroupId}")
    public ApiResponse<Void> deleteEventSeries(
            @PathVariable("recurrenceGroupId") final String recurrenceGroupId,
            @AuthenticationPrincipal final AuthUser authUser) {
        eventService.deleteEventSeries(recurrenceGroupId, authUser.getId());
        return ApiResponse.success(null);
    }

    /* 신규 규칙 기반 반복 일정 시리즈 전체(가상 회차 포함)를 한 번에 삭제 */
    @DeleteMapping("/recurrence-rules/{ruleId}")
    public ApiResponse<Void> deleteRecurrenceRule(
            @PathVariable("ruleId") final String ruleId,
            @AuthenticationPrincipal final AuthUser authUser) {
        eventService.deleteRecurrenceRule(ruleId, authUser.getId());
        return ApiResponse.success(null);
    }
}
