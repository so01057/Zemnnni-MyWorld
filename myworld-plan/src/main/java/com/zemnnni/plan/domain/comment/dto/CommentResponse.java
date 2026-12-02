package com.zemnnni.plan.domain.comment.dto;

import com.zemnnni.plan.domain.comment.entity.PlanEventComment;
import lombok.*;

import java.time.LocalDateTime;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CommentResponse {

    private String id;
    private String eventId;
    private String content;
    private String creator;
    private LocalDateTime createDt;

    public static CommentResponse of(PlanEventComment comment) {
        return CommentResponse.builder()
                .id(comment.getId())
                .eventId(comment.getEventId())
                .content(comment.getContent())
                .creator(comment.getCreator())
                .createDt(comment.getCreateDt())
                .build();
    }
}
