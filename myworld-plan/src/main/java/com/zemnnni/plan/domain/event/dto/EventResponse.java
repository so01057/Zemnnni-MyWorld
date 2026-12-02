package com.zemnnni.plan.domain.event.dto;

import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import lombok.*;

import java.time.LocalDateTime;
import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class EventResponse {

    private String id;
    private String calendarId;
    private String title;
    private String memo;
    private LocalDateTime startDt;
    private LocalDateTime endDt;
    private String allDayYn;
    private String color;
    private String creator;
    private LocalDateTime createDt;
    private String recurrenceGroupId; /* [레거시] 등록 시 즉시 전개하던 방식의 시리즈 묶음 ID */
    private String recurrenceRuleId;  /* 신규 규칙 기반 반복의 소속 규칙 ID - 가상/실체화 회차 모두 채워짐 */
    private boolean virtual;          /* true면 아직 실체화되지 않은 가상 회차(id가 "{ruleId}~{date}" 합성 키) */
    private String status;            /* 칸반 보드 상태 - TODO | IN_PROGRESS | DONE */
    private List<EventAssigneeResponse> assignees;

    public static EventResponse of(PlanEvent event, List<EventAssigneeResponse> assignees) {
        return EventResponse.builder()
                .id(event.getId())
                .calendarId(event.getCalendarId())
                .title(event.getTitle())
                .memo(event.getMemo())
                .startDt(event.getStartDt())
                .endDt(event.getEndDt())
                .allDayYn(event.getAllDayYn())
                .color(event.getColor())
                .creator(event.getCreator())
                .createDt(event.getCreateDt())
                .recurrenceGroupId(event.getRecurrenceGroupId())
                .recurrenceRuleId(event.getRecurrenceRuleId())
                .virtual(false)
                .status(event.getStatus())
                .assignees(assignees)
                .build();
    }

    /* 아직 실체화되지 않은 규칙 회차를 조회용으로 합성한 응답 - id는 "{ruleId}~{패턴 슬롯 날짜}", 상태는 항상 TODO(아직 아무 것도 안 한 상태) */
    public static EventResponse virtualOf(PlanRecurrenceRule rule, String virtualId, LocalDateTime start, LocalDateTime end,
                                           List<EventAssigneeResponse> assignees) {
        return EventResponse.builder()
                .id(virtualId)
                .calendarId(rule.getCalendarId())
                .title(rule.getTitle())
                .memo(rule.getMemo())
                .startDt(start)
                .endDt(end)
                .allDayYn(rule.getAllDayYn())
                .color(rule.getColor())
                .creator(rule.getCreator())
                .createDt(rule.getCreateDt())
                .recurrenceGroupId(null)
                .recurrenceRuleId(rule.getId())
                .virtual(true)
                .status("TODO")
                .assignees(assignees)
                .build();
    }
}
