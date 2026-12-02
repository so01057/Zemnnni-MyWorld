package com.zemnnni.plan.domain.todo.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class TodoUpdateRequest {

    private String content; /* null이면 내용 그대로 - 완료 토글만 하는 요청과 겸용 */
    private String doneYn;  /* null이면 완료 여부 그대로 - 내용 수정만 하는 요청과 겸용 */
}
