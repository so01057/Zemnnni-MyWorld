package com.zemnnni.plan.domain.event.dto;

import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class EventAssigneeResponse {

    private String userId;
    private String nickname; /* 해당 캘린더 내 별명 - 미설정 시 userId로 대체 */
}
