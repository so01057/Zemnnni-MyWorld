package com.zemnnni.plan.domain.event.dto;

import lombok.*;

import java.time.LocalDateTime;
import java.util.List;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class EventUpdateRequest {

    private String title;
    private String memo;
    private LocalDateTime startDt;
    private LocalDateTime endDt;
    private String allDayYn;
    private String color;
    private List<String> assigneeUserIds; /* 빈 배열이면 담당자 전원 해제, null이면 기존 값 유지 - 다른 필드와 동일한 부분 수정 규칙 */
    private String status; /* TODO | IN_PROGRESS | DONE - 칸반 보드에서 드래그로 칸을 옮길 때 이 필드만 채워 보낸다 */
}
