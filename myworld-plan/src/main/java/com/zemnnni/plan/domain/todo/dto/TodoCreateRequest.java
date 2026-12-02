package com.zemnnni.plan.domain.todo.dto;

import lombok.*;

import java.time.LocalDate;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class TodoCreateRequest {

    private String content;
    private LocalDate dueDate; /* 마감일 - 없어도 됨(단순 체크리스트 항목) */
}
