package com.zemnnni.plan.domain.calendar.dto;

import com.zemnnni.plan.domain.calendar.entity.PlanCalendar;
import lombok.*;

import java.util.List;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CalendarResponse {

    private String id;
    private String calendarName;
    private String color;
    private String ownerId;
    private String inviteCode;
    private String myRole;
    private List<CalendarMemberResponse> members; /* 상세 조회 시에만 채워짐 (목록 조회 시 null) */

    public static CalendarResponse of(PlanCalendar calendar, String myRole) {
        return CalendarResponse.builder()
                .id(calendar.getId())
                .calendarName(calendar.getCalendarName())
                .color(calendar.getColor())
                .ownerId(calendar.getOwnerId())
                .inviteCode(calendar.getInviteCode())
                .myRole(myRole)
                .build();
    }

    public static CalendarResponse ofDetail(PlanCalendar calendar, String myRole, List<CalendarMemberResponse> members) {
        CalendarResponse response = of(calendar, myRole);
        response.setMembers(members);
        return response;
    }
}
