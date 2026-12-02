/* ==========================================================================
   [myworld-plan] 일정(TODO) 비즈니스 로직 처리 클래스 (EventService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.event.service;

import com.zemnnni.plan.global.util.QueryRanges;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.calendar.dto.CalendarResponse;
import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import com.zemnnni.plan.domain.calendar.repository.PlanCalendarMemberRepository;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.constants.EventStatus;
import com.zemnnni.plan.domain.event.constants.MonthlyRecurrenceMode;
import com.zemnnni.plan.domain.event.constants.RecurrenceAdjustDirection;
import com.zemnnni.plan.domain.event.constants.RecurrenceType;
import com.zemnnni.plan.domain.event.dto.EventAssigneeResponse;
import com.zemnnni.plan.domain.event.dto.EventCreateRequest;
import com.zemnnni.plan.domain.event.dto.EventResponse;
import com.zemnnni.plan.domain.event.dto.EventUpdateRequest;
import com.zemnnni.plan.domain.event.dto.RecurrenceRuleCreateRequest;
import com.zemnnni.plan.domain.event.dto.RecurrenceRuleResponse;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceExclusion;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRuleAssignee;
import com.zemnnni.plan.domain.event.repository.PlanEventAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceExclusionRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleAssigneeRepository;
import com.zemnnni.plan.domain.event.repository.PlanRecurrenceRuleRepository;
import com.zemnnni.plan.domain.holiday.repository.PlanHolidayRepository;
import com.zemnnni.plan.domain.notification.service.NotificationService;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.DayOfWeek;
import java.time.Duration;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class EventService {

    /* 가상 회차 합성 ID 구분자 - "{ruleId}~{패턴 슬롯 날짜}". ULID(소문자+숫자 26자)엔 '~'가 절대 나오지 않아 충돌 없음 */
    private static final String VIRTUAL_ID_DELIMITER = "~";
    /* [레거시] 주말/공휴일 회피 이동 시 최대 탐색 일수 - 연속 휴일 극단 케이스에서 무한루프 방지 */
    private static final int MAX_ADJUST_STEPS = 14;

    private final PlanEventRepository eventRepository;
    private final PlanEventAssigneeRepository eventAssigneeRepository;
    private final PlanCalendarMemberRepository memberRepository;
    private final CalendarService calendarService;
    private final PlanEventCommentRepository eventCommentRepository;
    private final PlanEventTodoRepository eventTodoRepository;
    private final PlanHolidayRepository holidayRepository;
    private final PlanRecurrenceRuleRepository recurrenceRuleRepository;
    private final PlanRecurrenceExclusionRepository recurrenceExclusionRepository;
    private final PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository;
    private final RecurrenceExpansionService recurrenceExpansionService;
    private final NotificationService notificationService;

    /* 수동 생성자 주입 강제 표준 준수 */
    public EventService(PlanEventRepository eventRepository, PlanEventAssigneeRepository eventAssigneeRepository, PlanCalendarMemberRepository memberRepository,
                         CalendarService calendarService, PlanEventCommentRepository eventCommentRepository, PlanEventTodoRepository eventTodoRepository,
                         PlanHolidayRepository holidayRepository,
                         PlanRecurrenceRuleRepository recurrenceRuleRepository, PlanRecurrenceExclusionRepository recurrenceExclusionRepository,
                         PlanRecurrenceRuleAssigneeRepository recurrenceRuleAssigneeRepository,
                         RecurrenceExpansionService recurrenceExpansionService,
                         NotificationService notificationService) {
        this.eventRepository                  = eventRepository;
        this.eventAssigneeRepository          = eventAssigneeRepository;
        this.memberRepository                 = memberRepository;
        this.calendarService                  = calendarService;
        this.eventCommentRepository           = eventCommentRepository;
        this.eventTodoRepository              = eventTodoRepository;
        this.holidayRepository                = holidayRepository;
        this.recurrenceRuleRepository         = recurrenceRuleRepository;
        this.recurrenceExclusionRepository    = recurrenceExclusionRepository;
        this.recurrenceRuleAssigneeRepository = recurrenceRuleAssigneeRepository;
        this.recurrenceExpansionService       = recurrenceExpansionService;
        this.notificationService              = notificationService;
    }

    /* 같은 캘린더의 다른 멤버들에게 새 일정/반복 규칙 등록을 알림 - 등록자 본인은 제외 */
    private void notifyOtherMembers(final String calendarId, final String actorUserId, final String eventId, final String title) {
        memberRepository.findAllByCalendarId(calendarId).stream()
                .map(PlanCalendarMember::getUserId)
                .filter(uid -> !uid.equals(actorUserId))
                .forEach(uid -> notificationService.notify(uid, "새 일정 등록", title + " 일정이 등록되었습니다.", eventId));
    }

    /**
     * 지정 기간과 겹치는 일정 목록 조회.
     * calendarId가 주어지면 해당 캘린더(멤버십 필수) 하나만, 없으면 내가 속한 모든 캘린더를 합쳐 조회한다.
     * 실제 저장된 row(단건/레거시 시리즈/규칙 override) + 아직 실체화되지 않은 규칙 가상 회차를 합쳐서 반환한다.
     */
    public List<EventResponse> getEventsInRange(final String calendarId, final String userId,
                                                 final LocalDateTime from, final LocalDateTime to) {
        QueryRanges.check(from.toLocalDate(), to.toLocalDate());
        final List<String> calendarIds;
        if (calendarId != null && !calendarId.isBlank()) {
            calendarService.requireMembership(calendarId, userId);
            calendarIds = List.of(calendarId);
        } else {
            calendarIds = memberRepository.findAllByUserId(userId).stream()
                    .map(PlanCalendarMember::getCalendarId)
                    .collect(Collectors.toList());
        }

        if (calendarIds.isEmpty()) {
            return List.of();
        }

        final List<PlanEvent> events = eventRepository.findInRange(calendarIds, from, to);
        final Map<String, String> nicknameMap = buildNicknameMap(calendarIds);
        final Map<String, List<PlanEventAssignee>> assigneesByEvent = groupAssigneesByEvent(events);

        final List<EventResponse> responses = new ArrayList<>();
        for (PlanEvent e : events) {
            responses.add(EventResponse.of(e, toAssigneeResponses(e, assigneesByEvent.get(e.getId()), nicknameMap)));
        }
        responses.addAll(expandVirtualOccurrences(calendarIds, from, to, events, nicknameMap));
        responses.sort(Comparator.comparing(EventResponse::getStartDt));
        return responses;
    }

    /* 반복 일정 관리 화면 - 내가 속한 모든 캘린더의 반복 규칙을 한 번에 조회한다.
       회차는 조회 시점에 가상으로 전개될 뿐이라, "이 반복 일정 자체"를 보고 관리할 곳이 이 목록뿐이다. */
    public List<RecurrenceRuleResponse> getRecurrenceRules(final String userId) {
        final List<String> calendarIds = memberRepository.findAllByUserId(userId).stream()
                .map(PlanCalendarMember::getCalendarId)
                .collect(Collectors.toList());
        if (calendarIds.isEmpty()) {
            return List.of();
        }

        final Map<String, String> calendarNames = calendarService.getMyCalendars(userId).stream()
                .collect(Collectors.toMap(CalendarResponse::getId, CalendarResponse::getCalendarName));

        return recurrenceRuleRepository.findAllByCalendarIdInOrderByAnchorStartDtDesc(calendarIds).stream()
                .map(rule -> RecurrenceRuleResponse.of(rule, calendarNames.get(rule.getCalendarId())))
                .collect(Collectors.toList());
    }

    /* 활성 규칙들을 구간에 맞춰 전개하고, 이미 override row가 있거나 제외된 날짜는 걸러 가상 회차만 만든다.
       규칙 테이블/제외 테이블 조회는 전부 구간·규칙 집합 기준 벌크 조회라 N+1이 없다. */
    private List<EventResponse> expandVirtualOccurrences(final List<String> calendarIds, final LocalDateTime from, final LocalDateTime to,
                                                           final List<PlanEvent> realEvents, final Map<String, String> nicknameMap) {
        final LocalDate fromDate = from.toLocalDate();
        final LocalDate toDate = to.toLocalDate();
        final List<PlanRecurrenceRule> rules = recurrenceRuleRepository.findActiveInRange(calendarIds, to, fromDate);
        if (rules.isEmpty()) {
            return List.of();
        }
        final List<String> ruleIds = rules.stream().map(PlanRecurrenceRule::getId).toList();

        final Set<String> overriddenKeys = realEvents.stream()
                .filter(e -> e.getRecurrenceRuleId() != null && e.getOriginalLocdate() != null)
                .map(e -> e.getRecurrenceRuleId() + VIRTUAL_ID_DELIMITER + e.getOriginalLocdate())
                .collect(Collectors.toSet());

        final Map<String, Set<LocalDate>> exclusionsByRule = recurrenceExclusionRepository
                .findAllByRuleIdInAndExcludedDateBetween(ruleIds, fromDate, toDate).stream()
                .collect(Collectors.groupingBy(PlanRecurrenceExclusion::getRuleId,
                        Collectors.mapping(PlanRecurrenceExclusion::getExcludedDate, Collectors.toSet())));

        final Map<String, List<PlanRecurrenceRuleAssignee>> ruleAssigneesByRule = recurrenceRuleAssigneeRepository
                .findAllByRuleIdIn(ruleIds).stream()
                .collect(Collectors.groupingBy(PlanRecurrenceRuleAssignee::getRuleId));

        final List<EventResponse> virtualResponses = new ArrayList<>();
        for (PlanRecurrenceRule rule : rules) {
            final Set<LocalDate> excluded = exclusionsByRule.getOrDefault(rule.getId(), Set.of());
            final List<EventAssigneeResponse> assignees =
                    toRuleAssigneeResponses(rule, ruleAssigneesByRule.get(rule.getId()), nicknameMap);

            for (LocalDate patternDate : recurrenceExpansionService.occurrenceDates(rule, fromDate, toDate)) {
                if (excluded.contains(patternDate)) {
                    continue;
                }
                if (overriddenKeys.contains(rule.getId() + VIRTUAL_ID_DELIMITER + patternDate)) {
                    continue;
                }

                final LocalDate adjustedDate = recurrenceExpansionService.applyAvoidance(patternDate, rule);
                final LocalDateTime start = adjustedDate.atTime(rule.getAnchorStartDt().toLocalTime());
                final LocalDateTime end = start.plusMinutes(rule.getDurationMinutes());
                if (end.isBefore(from) || start.isAfter(to)) {
                    continue; /* 회피로 밀려서 요청 구간을 벗어난 경우 */
                }

                final String virtualId = rule.getId() + VIRTUAL_ID_DELIMITER + patternDate;
                virtualResponses.add(EventResponse.virtualOf(rule, virtualId, start, end, assignees));
            }
        }
        return virtualResponses;
    }

    /* calendarId|userId -> nickname 맵. 별명을 캘린더별로 다르게 설정할 수 있으므로 단순 userId 매핑으로는 부족함 */
    private Map<String, String> buildNicknameMap(final List<String> calendarIds) {
        return memberRepository.findAllByCalendarIdIn(calendarIds).stream()
                .collect(Collectors.toMap(
                        m -> m.getCalendarId() + "|" + m.getUserId(),
                        m -> m.getNickname() == null ? "" : m.getNickname(),
                        (a, b) -> a));
    }

    private Map<String, List<PlanEventAssignee>> groupAssigneesByEvent(final List<PlanEvent> events) {
        final List<String> eventIds = events.stream().map(PlanEvent::getId).toList();
        if (eventIds.isEmpty()) {
            return Map.of();
        }
        return eventAssigneeRepository.findAllByEventIdIn(eventIds).stream()
                .collect(Collectors.groupingBy(PlanEventAssignee::getEventId));
    }

    private List<EventAssigneeResponse> toAssigneeResponses(final PlanEvent event, final List<PlanEventAssignee> assignees,
                                                              final Map<String, String> nicknameMap) {
        if (assignees == null || assignees.isEmpty()) {
            return List.of();
        }
        return assignees.stream()
                .map(a -> {
                    final String nickname = nicknameMap.get(event.getCalendarId() + "|" + a.getUserId());
                    return EventAssigneeResponse.builder()
                            .userId(a.getUserId())
                            .nickname((nickname != null && !nickname.isBlank()) ? nickname : a.getUserId())
                            .build();
                })
                .toList();
    }

    private List<EventAssigneeResponse> toRuleAssigneeResponses(final PlanRecurrenceRule rule, final List<PlanRecurrenceRuleAssignee> assignees,
                                                                  final Map<String, String> nicknameMap) {
        if (assignees == null || assignees.isEmpty()) {
            return List.of();
        }
        return assignees.stream()
                .map(a -> {
                    final String nickname = nicknameMap.get(rule.getCalendarId() + "|" + a.getUserId());
                    return EventAssigneeResponse.builder()
                            .userId(a.getUserId())
                            .nickname((nickname != null && !nickname.isBlank()) ? nickname : a.getUserId())
                            .build();
                })
                .toList();
    }

    /* null이면 "그대로 둠", 비어있으면 "전원 해제"를 표현하기 위해 원본 리스트를 그대로 넘기되
       중복 제거 + 공백 문자열 제거만 수행 */
    private List<String> normalizeAssigneeIds(final List<String> assigneeUserIds) {
        if (assigneeUserIds == null) {
            return null;
        }
        return assigneeUserIds.stream()
                .filter(id -> id != null && !id.isBlank())
                .collect(Collectors.toCollection(LinkedHashSet::new))
                .stream().toList();
    }

    private void validateAssignees(final String calendarId, final List<String> assigneeUserIds) {
        if (assigneeUserIds == null) {
            return;
        }
        for (String assigneeUserId : assigneeUserIds) {
            if (!memberRepository.existsByCalendarIdAndUserId(calendarId, assigneeUserId)) {
                throw new ZemnnniException(PlanErrorCode.ASSIGNEE_NOT_MEMBER);
            }
        }
    }

    private void saveAssignees(final String eventId, final List<String> assigneeUserIds, final String userId) {
        if (assigneeUserIds == null || assigneeUserIds.isEmpty()) {
            return;
        }
        final List<PlanEventAssignee> rows = new ArrayList<>();
        for (String uid : assigneeUserIds) {
            final PlanEventAssignee row = PlanEventAssignee.builder()
                    .id(UlidUtils.generate())
                    .eventId(eventId)
                    .userId(uid)
                    .build();
            rows.add(row);
        }
        eventAssigneeRepository.saveAll(rows);
    }

    @Transactional
    public EventResponse createEvent(final EventCreateRequest request, final String userId) {
        calendarService.requireMembership(request.getCalendarId(), userId);
        validateRange(request.getStartDt(), request.getEndDt());
        final List<String> assigneeUserIds = normalizeAssigneeIds(request.getAssigneeUserIds());
        validateAssignees(request.getCalendarId(), assigneeUserIds);

        final PlanEvent event = PlanEvent.builder()
                .id(UlidUtils.generate())
                .calendarId(request.getCalendarId())
                .title(request.getTitle())
                .memo(request.getMemo())
                .startDt(request.getStartDt())
                .endDt(request.getEndDt())
                .allDayYn(request.getAllDayYn() != null ? request.getAllDayYn() : YnUtils.N)
                .color(request.getColor())
                .status(EventStatus.TODO.name())
                .build();
        eventRepository.save(event);
        saveAssignees(event.getId(), assigneeUserIds, userId);

        log.info("[EventService] 일정 생성 완료 - ID: {}, CalendarId: {}, User: {}", event.getId(), event.getCalendarId(), userId);
        notifyOtherMembers(event.getCalendarId(), userId, event.getId(), event.getTitle());
        final Map<String, String> nicknameMap = buildNicknameMap(List.of(event.getCalendarId()));
        return EventResponse.of(event, toAssigneeResponses(event, eventAssigneeRepository.findAllByEventId(event.getId()), nicknameMap));
    }

    /**
     * 반복 규칙을 생성한다. 등록 시점에는 규칙 row 하나(+ 담당자 템플릿)만 저장하고,
     * 회차는 조회 시점에 RecurrenceExpansionService가 구간에 맞춰 전개한다(회차별 row를 미리 만들지 않음).
     */
    @Transactional
    public RecurrenceRuleResponse createRecurrenceRule(final RecurrenceRuleCreateRequest request, final String userId) {
        calendarService.requireMembership(request.getCalendarId(), userId);
        validateRange(request.getStartDt(), request.getEndDt());
        final List<String> assigneeUserIds = normalizeAssigneeIds(request.getAssigneeUserIds());
        validateAssignees(request.getCalendarId(), assigneeUserIds);

        final RecurrenceType recurrenceType = recurrenceExpansionService.parseRecurrenceType(request.getRecurrenceType());
        final LocalDate anchorDate = request.getStartDt().toLocalDate();
        if (request.getRecurrenceUntil() != null && request.getRecurrenceUntil().isBefore(anchorDate)) {
            throw new ZemnnniException(PlanErrorCode.RECURRENCE_END_BEFORE_START);
        }

        final boolean avoidWeekend = YnUtils.isY(request.getAvoidWeekendYn());
        final boolean avoidHoliday = YnUtils.isY(request.getAvoidHolidayYn());
        final RecurrenceAdjustDirection direction = (avoidWeekend || avoidHoliday)
                ? recurrenceExpansionService.parseAdjustDirection(request.getAdjustDirection())
                : null;

        String weekdaysCsv = null;
        if (recurrenceType == RecurrenceType.WEEKLY) {
            recurrenceExpansionService.validateWeekdays(request.getWeekdays());
            final List<Integer> weekdays = (request.getWeekdays() == null || request.getWeekdays().isEmpty())
                    ? List.of(recurrenceExpansionService.toWeekdayIndex(anchorDate.getDayOfWeek()))
                    : request.getWeekdays();
            weekdaysCsv = recurrenceExpansionService.weekdaysToCsv(weekdays);
        }

        MonthlyRecurrenceMode monthlyMode = null;
        if (recurrenceType == RecurrenceType.MONTHLY) {
            monthlyMode = recurrenceExpansionService.parseMonthlyModeOrDefault(request.getMonthlyMode());
            if (monthlyMode == MonthlyRecurrenceMode.NTH_WEEKDAY) {
                recurrenceExpansionService.validateNthWeekday(request.getWeekOfMonth(), request.getDayOfWeek());
            }
        }

        final PlanRecurrenceRule rule = PlanRecurrenceRule.builder()
                .id(UlidUtils.generate())
                .calendarId(request.getCalendarId())
                .title(request.getTitle())
                .memo(request.getMemo())
                .anchorStartDt(request.getStartDt())
                .durationMinutes((int) Duration.between(request.getStartDt(), request.getEndDt()).toMinutes())
                .allDayYn(request.getAllDayYn() != null ? request.getAllDayYn() : YnUtils.N)
                .color(request.getColor())
                .recurrenceType(recurrenceType.name())
                .weekdays(weekdaysCsv)
                .monthlyMode(monthlyMode != null ? monthlyMode.name() : null)
                .weekOfMonth(request.getWeekOfMonth())
                .dayOfWeek(request.getDayOfWeek())
                .anchorDate(anchorDate)
                .untilDate(request.getRecurrenceUntil())
                .avoidWeekendYn(avoidWeekend ? YnUtils.Y : null)
                .avoidHolidayYn(avoidHoliday ? YnUtils.Y : null)
                .adjustDirection(direction != null ? direction.name() : null)
                .build();
        recurrenceRuleRepository.save(rule);

        if (assigneeUserIds != null && !assigneeUserIds.isEmpty()) {
            final List<PlanRecurrenceRuleAssignee> rows = new ArrayList<>();
            for (String uid : assigneeUserIds) {
                rows.add(PlanRecurrenceRuleAssignee.builder()
                        .id(UlidUtils.generate())
                        .ruleId(rule.getId())
                        .userId(uid)
                        .build());
            }
            recurrenceRuleAssigneeRepository.saveAll(rows);
        }

        log.info("[EventService] 반복 규칙 생성 완료 - ruleId: {}, type: {}, until: {}, CalendarId: {}, User: {}",
                rule.getId(), recurrenceType, request.getRecurrenceUntil(), request.getCalendarId(), userId);
        notifyOtherMembers(rule.getCalendarId(), userId, rule.getId(), rule.getTitle());
        return RecurrenceRuleResponse.of(rule);
    }

    /* 규칙 전체(가상 회차 포함) 삭제 - 실체화된 override row와 그 댓글/담당자, 제외 목록, 담당자 템플릿, 규칙 자체를 정리 */
    @Transactional
    public void deleteRecurrenceRule(final String ruleId, final String userId) {
        final PlanRecurrenceRule rule = findRule(ruleId);
        calendarService.requireMembership(rule.getCalendarId(), userId);

        final List<PlanEvent> overrides = eventRepository.findAllByRecurrenceRuleId(ruleId);
        for (PlanEvent event : overrides) {
            eventCommentRepository.deleteAllByEventId(event.getId());
            eventAssigneeRepository.deleteAllByEventId(event.getId());
            eventTodoRepository.deleteAllByEventId(event.getId());
        }
        if (!overrides.isEmpty()) {
            eventRepository.deleteAll(overrides);
        }
        recurrenceExclusionRepository.deleteAllByRuleId(ruleId);
        recurrenceRuleAssigneeRepository.deleteAllByRuleId(ruleId);
        recurrenceRuleRepository.delete(rule);

        log.info("[EventService] 반복 규칙 전체 삭제 완료 - ruleId: {}, override {}건, User: {}", ruleId, overrides.size(), userId);
    }

    /* 알림 클릭 시 딥링크로 단건 조회 - 체크리스트가 딸린 이벤트는 항상 실체화된 row이므로 가상 ID 처리 불필요 */
    public EventResponse getEvent(final String id, final String userId) {
        final PlanEvent event = findEvent(id);
        calendarService.requireMembership(event.getCalendarId(), userId);
        final Map<String, String> nicknameMap = buildNicknameMap(List.of(event.getCalendarId()));
        return EventResponse.of(event, toAssigneeResponses(event, eventAssigneeRepository.findAllByEventId(event.getId()), nicknameMap));
    }

    /* id가 실제 row면 그대로 조회, 가상 회차 합성 ID면 이미 실체화된 row가 있으면 그것을, 없으면 새로 실체화해서 반환한다.
       PUT(단일 회차 수정)과 댓글 작성(POST)에서 사용 - "처음 손댈 때 실체화(copy-on-write)" 지점.
       반환 전에 요청자가 일정 캘린더의 멤버인지 검사한다(일반 ID·가상 ID 모두) - 할 일·댓글 API의 접근 검사도 여기에 기댄다. */
    @Transactional
    public PlanEvent resolveOrMaterialize(final String id, final String userId) {
        if (!isVirtualId(id)) {
            final PlanEvent event = findEvent(id);
            calendarService.requireMembership(event.getCalendarId(), userId);
            return event;
        }
        final String[] parsed = parseVirtualId(id);
        final String ruleId = parsed[0];
        final LocalDate patternDate = LocalDate.parse(parsed[1]);
        final PlanRecurrenceRule rule = findRule(ruleId);
        calendarService.requireMembership(rule.getCalendarId(), userId);

        return eventRepository.findByRecurrenceRuleIdAndOriginalLocdate(ruleId, patternDate)
                .orElseGet(() -> materializeOccurrence(rule, patternDate, userId));
    }

    /* 댓글 목록 조회(GET)처럼 side effect 없이 "이미 실체화됐으면 그 row, 아니면 null"이 필요한 경우 사용.
       resolveOrMaterialize와 같이 반환 전에 멤버 검사를 한다. */
    public PlanEvent findMaterializedIfExists(final String id, final String userId) {
        if (!isVirtualId(id)) {
            final PlanEvent event = findEvent(id);
            calendarService.requireMembership(event.getCalendarId(), userId);
            return event;
        }
        final String[] parsed = parseVirtualId(id);
        final PlanRecurrenceRule rule = findRule(parsed[0]);
        calendarService.requireMembership(rule.getCalendarId(), userId);
        return eventRepository.findByRecurrenceRuleIdAndOriginalLocdate(parsed[0], LocalDate.parse(parsed[1])).orElse(null);
    }

    private PlanEvent materializeOccurrence(final PlanRecurrenceRule rule, final LocalDate patternDate, final String userId) {
        final LocalDate adjustedDate = recurrenceExpansionService.applyAvoidance(patternDate, rule);
        final LocalDateTime start = adjustedDate.atTime(rule.getAnchorStartDt().toLocalTime());
        final PlanEvent event = PlanEvent.builder()
                .id(UlidUtils.generate())
                .calendarId(rule.getCalendarId())
                .title(rule.getTitle())
                .memo(rule.getMemo())
                .startDt(start)
                .endDt(start.plusMinutes(rule.getDurationMinutes()))
                .allDayYn(rule.getAllDayYn())
                .color(rule.getColor())
                .recurrenceRuleId(rule.getId())
                .originalLocdate(patternDate)
                .status(EventStatus.TODO.name())
                .build();
        eventRepository.save(event);

        final List<String> defaultAssigneeIds = recurrenceRuleAssigneeRepository.findAllByRuleId(rule.getId()).stream()
                .map(PlanRecurrenceRuleAssignee::getUserId)
                .toList();
        saveAssignees(event.getId(), defaultAssigneeIds, userId);

        log.info("[EventService] 반복 회차 실체화 완료 - ruleId: {}, patternDate: {}, eventId: {}, User: {}",
                rule.getId(), patternDate, event.getId(), userId);
        return event;
    }

    private boolean isVirtualId(final String id) {
        return id != null && id.contains(VIRTUAL_ID_DELIMITER);
    }

    private String[] parseVirtualId(final String id) {
        final int idx = id.indexOf(VIRTUAL_ID_DELIMITER);
        return new String[] { id.substring(0, idx), id.substring(idx + 1) };
    }

    private PlanRecurrenceRule findRule(final String ruleId) {
        return recurrenceRuleRepository.findById(ruleId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.RECURRENCE_RULE_NOT_FOUND));
    }

    private EventStatus parseEventStatus(final String value) {
        try {
            return EventStatus.valueOf(value);
        } catch (Exception e) {
            throw new ZemnnniException(PlanErrorCode.EVENT_STATUS_INVALID);
        }
    }

    /* [레거시 전용] 주말/공휴일 회피 적용 - reconcileForHolidayChanges에서만 사용.
       신규 규칙 기반 회차는 RecurrenceExpansionService.applyAvoidance가 조회 시점에 매번 새로 계산한다. */
    private LocalDate adjustForAvoidance(final LocalDate date, final boolean avoidWeekend, final boolean avoidHoliday,
                                          final RecurrenceAdjustDirection direction) {
        if (!avoidWeekend && !avoidHoliday) {
            return date;
        }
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

    /**
     * [레거시 전용] 공휴일 동기화 결과 특정 날짜들의 휴일 여부가 바뀌었을 때, 그 날짜 근방(±MAX_ADJUST_STEPS)에
     * originalLocdate를 가진 회피 옵션 회차들만 골라 originalLocdate 기준으로 회피 로직을 다시 돌린다.
     * 신규 규칙 기반 회차(recurrenceRuleId 있음)는 avoidWeekendYn/avoidHolidayYn을 채우지 않으므로
     * 아래 스킵 가드에 걸려 안전하게 무시된다 - 그쪽은 조회 시점에 항상 최신 공휴일로 다시 계산되기 때문에 이 배치가 필요 없다.
     */
    @Transactional
    public int reconcileForHolidayChanges(final Set<LocalDate> changedDates) {
        if (changedDates == null || changedDates.isEmpty()) {
            return 0;
        }

        final LocalDate from = changedDates.stream().min(LocalDate::compareTo).get().minusDays(MAX_ADJUST_STEPS);
        final LocalDate to = changedDates.stream().max(LocalDate::compareTo).get().plusDays(MAX_ADJUST_STEPS);
        final List<PlanEvent> candidates = eventRepository.findAllByOriginalLocdateBetween(from, to);

        int updatedCount = 0;
        for (PlanEvent event : candidates) {
            final boolean avoidWeekend = YnUtils.isY(event.getAvoidWeekendYn());
            final boolean avoidHoliday = YnUtils.isY(event.getAvoidHolidayYn());
            if (!avoidWeekend && !avoidHoliday) {
                continue;
            }

            final RecurrenceAdjustDirection direction;
            try {
                direction = RecurrenceAdjustDirection.valueOf(event.getAdjustDirection());
            } catch (Exception e) {
                continue;
            }

            final LocalDate recalculated = adjustForAvoidance(event.getOriginalLocdate(), avoidWeekend, avoidHoliday, direction);
            final LocalDate currentDate = event.getStartDt().toLocalDate();
            if (recalculated.equals(currentDate)) {
                continue;
            }

            final Duration duration = Duration.between(event.getStartDt(), event.getEndDt());
            final LocalDateTime newStart = recalculated.atTime(event.getStartDt().toLocalTime());
            event.setStartDt(newStart);
            event.setEndDt(newStart.plus(duration));
            eventRepository.save(event);
            updatedCount++;

            log.info("[EventService] 공휴일 변경으로 일정 재조정 - ID: {}, {} -> {}", event.getId(), currentDate, recalculated);
        }
        return updatedCount;
    }

    @Transactional
    public EventResponse updateEvent(final String eventId, final EventUpdateRequest request, final String userId) {
        final PlanEvent event = resolveOrMaterialize(eventId, userId);

        if (request.getTitle() != null) {
            event.setTitle(request.getTitle());
        }
        if (request.getMemo() != null) {
            event.setMemo(request.getMemo());
        }
        if (request.getStartDt() != null) {
            event.setStartDt(request.getStartDt());
        }
        if (request.getEndDt() != null) {
            event.setEndDt(request.getEndDt());
        }
        if (request.getAllDayYn() != null) {
            event.setAllDayYn(request.getAllDayYn());
        }
        if (request.getColor() != null) {
            event.setColor(request.getColor());
        }
        if (request.getStatus() != null) {
            event.setStatus(parseEventStatus(request.getStatus()).name());
        }
        validateRange(event.getStartDt(), event.getEndDt());

        final List<String> assigneeUserIds = normalizeAssigneeIds(request.getAssigneeUserIds());
        if (request.getAssigneeUserIds() != null) {
            validateAssignees(event.getCalendarId(), assigneeUserIds);
            eventAssigneeRepository.deleteAllByEventId(event.getId());
            eventAssigneeRepository.flush();
            saveAssignees(event.getId(), assigneeUserIds, userId);
        }

        eventRepository.save(event);

        log.info("[EventService] 일정 수정 완료 - ID: {}, User: {}", event.getId(), userId);
        final Map<String, String> nicknameMap = buildNicknameMap(List.of(event.getCalendarId()));
        return EventResponse.of(event, toAssigneeResponses(event, eventAssigneeRepository.findAllByEventId(event.getId()), nicknameMap));
    }

    /* id가 가상 회차면 실체화 없이 제외(exclusion) row만 추가한다. 실제 row를 지울 때, 그 row가 규칙 회차의
       override였다면(=이미 한 번 수정됐던 회차) 삭제와 동시에 같은 자리를 제외 처리해야 "가상 기본값"으로 되살아나지 않는다. */
    @Transactional
    public void deleteEvent(final String eventId, final String userId) {
        if (isVirtualId(eventId)) {
            final String[] parsed = parseVirtualId(eventId);
            final PlanRecurrenceRule rule = findRule(parsed[0]);
            calendarService.requireMembership(rule.getCalendarId(), userId);
            final LocalDate patternDate = LocalDate.parse(parsed[1]);
            addExclusionIfAbsent(rule.getId(), patternDate, userId);
            log.info("[EventService] 반복 회차 제외 완료(가상) - ruleId: {}, patternDate: {}, User: {}", rule.getId(), patternDate, userId);
            return;
        }

        final PlanEvent event = findEvent(eventId);
        calendarService.requireMembership(event.getCalendarId(), userId);

        eventCommentRepository.deleteAllByEventId(eventId);
        eventAssigneeRepository.deleteAllByEventId(eventId);
        eventTodoRepository.deleteAllByEventId(eventId);
        eventRepository.delete(event);

        if (event.getRecurrenceRuleId() != null && event.getOriginalLocdate() != null) {
            addExclusionIfAbsent(event.getRecurrenceRuleId(), event.getOriginalLocdate(), userId);
        }
        log.info("[EventService] 일정 삭제 완료 - ID: {}, User: {}", eventId, userId);
    }

    private void addExclusionIfAbsent(final String ruleId, final LocalDate date, final String userId) {
        if (recurrenceExclusionRepository.existsByRuleIdAndExcludedDate(ruleId, date)) {
            return;
        }
        final PlanRecurrenceExclusion exclusion = PlanRecurrenceExclusion.builder()
                .id(UlidUtils.generate())
                .ruleId(ruleId)
                .excludedDate(date)
                .build();
        recurrenceExclusionRepository.save(exclusion);
    }

    /* [레거시] 등록 시 즉시 전개하던 방식의 반복 일정 시리즈(같은 recurrenceGroupId) 전체 삭제 */
    @Transactional
    public void deleteEventSeries(final String recurrenceGroupId, final String userId) {
        final List<PlanEvent> series = eventRepository.findAllByRecurrenceGroupId(recurrenceGroupId);
        if (series.isEmpty()) {
            throw new ZemnnniException(PlanErrorCode.RECURRENCE_SERIES_NOT_FOUND);
        }
        calendarService.requireMembership(series.get(0).getCalendarId(), userId);

        for (PlanEvent event : series) {
            eventCommentRepository.deleteAllByEventId(event.getId());
            eventAssigneeRepository.deleteAllByEventId(event.getId());
            eventTodoRepository.deleteAllByEventId(event.getId());
        }
        eventRepository.deleteAll(series);
        log.info("[EventService] 반복 일정 시리즈 전체 삭제 완료 - groupId: {}, {}건, User: {}", recurrenceGroupId, series.size(), userId);
    }

    private PlanEvent findEvent(final String eventId) {
        return eventRepository.findById(eventId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.EVENT_NOT_FOUND));
    }

    private void validateRange(final LocalDateTime startDt, final LocalDateTime endDt) {
        if (startDt == null || endDt == null || endDt.isBefore(startDt)) {
            throw new ZemnnniException(PlanErrorCode.EVENT_END_BEFORE_START);
        }
    }
}
