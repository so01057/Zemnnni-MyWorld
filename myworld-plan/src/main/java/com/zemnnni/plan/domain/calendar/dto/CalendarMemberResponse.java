package com.zemnnni.plan.domain.calendar.dto;

import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CalendarMemberResponse {

    private String userId;
    private String memberRole;
    private String nickname; /* 이 캘린더 안에서 직접 설정한 별명 원본값 - 미설정 시 null (설정 폼 프리필용) */
    private String displayName; /* 화면에 그대로 뿌리는 표시명 - nickname 미설정 시 계정 닉네임/대체값으로 채워짐 */
    private String color;

    public static CalendarMemberResponse of(PlanCalendarMember member, String displayName) {
        return CalendarMemberResponse.builder()
                .userId(member.getUserId())
                .memberRole(member.getMemberRole())
                .nickname(member.getNickname())
                .displayName(displayName)
                .color(member.getColor())
                .build();
    }
}
