package com.zemnnni.plan.domain.todo.dto;

import com.zemnnni.plan.domain.todo.entity.PlanEventTodo;
import lombok.*;

import java.time.LocalDate;
import java.time.LocalDateTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class TodoResponse {

    private String id;
    private String eventId;
    private String content;
    private String doneYn;
    private Integer sortOrder;
    private LocalDate dueDate;
    private String creator;
    private LocalDateTime createDt;

    public static TodoResponse of(PlanEventTodo todo) {
        return TodoResponse.builder()
                .id(todo.getId())
                .eventId(todo.getEventId())
                .content(todo.getContent())
                .doneYn(todo.getDoneYn())
                .sortOrder(todo.getSortOrder())
                .dueDate(todo.getDueDate())
                .creator(todo.getCreator())
                .createDt(todo.getCreateDt())
                .build();
    }
}
