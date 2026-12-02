package com.zemnnni.plan.domain.event.dto;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import lombok.*;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class RecurrenceRuleResponse {

    private String id;
    private String calendarId;
    private String calendarName;
    private String title;
    private LocalDateTime anchorStartDt;
    private String recurrenceType;
    private String weekdays;
    private String monthlyMode;
    private Integer weekOfMonth;
    private Integer dayOfWeek;
    private String allDayYn;
    private LocalDate untilDate;

    public static RecurrenceRuleResponse of(final PlanRecurrenceRule rule) {
        return RecurrenceRuleResponse.builder()
                .id(rule.getId())
                .calendarId(rule.getCalendarId())
                .title(rule.getTitle())
                .anchorStartDt(rule.getAnchorStartDt())
                .recurrenceType(rule.getRecurrenceType())
                .weekdays(rule.getWeekdays())
                .monthlyMode(rule.getMonthlyMode())
                .weekOfMonth(rule.getWeekOfMonth())
                .dayOfWeek(rule.getDayOfWeek())
                .allDayYn(rule.getAllDayYn())
                .untilDate(rule.getUntilDate())
                .build();
    }

    public static RecurrenceRuleResponse of(final PlanRecurrenceRule rule, final String calendarName) {
        RecurrenceRuleResponse response = of(rule);
        response.setCalendarName(calendarName);
        return response;
    }
}
