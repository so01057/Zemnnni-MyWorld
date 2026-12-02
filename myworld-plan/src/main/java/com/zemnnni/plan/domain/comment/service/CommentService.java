/* ==========================================================================
   [myworld-plan] 일정 댓글 비즈니스 로직 처리 클래스 (CommentService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.comment.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.comment.dto.CommentCreateRequest;
import com.zemnnni.plan.domain.comment.dto.CommentResponse;
import com.zemnnni.plan.domain.comment.entity.PlanEventComment;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.service.EventService;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.domain.Limit;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class CommentService {

    /* 일정 하나에 보여줄 최대 댓글 수. 넘으면 최근 것만 */
    static final int MAX_COMMENTS = 100;

    private final PlanEventCommentRepository commentRepository;
    private final PlanEventRepository eventRepository;
    private final CalendarService calendarService;
    private final EventService eventService;

    /* 수동 생성자 주입 강제 표준 준수 */
    public CommentService(PlanEventCommentRepository commentRepository, PlanEventRepository eventRepository, CalendarService calendarService,
                           EventService eventService) {
        this.commentRepository = commentRepository;
        this.eventRepository   = eventRepository;
        this.calendarService   = calendarService;
        this.eventService      = eventService;
    }

    /* eventId가 아직 실체화되지 않은 반복 회차 가상 ID면(=댓글이 있을 수 없음) side effect 없이 빈 목록만 반환 */
    public List<CommentResponse> getComments(final String eventId, final String userId) {
        final PlanEvent materialized = eventService.findMaterializedIfExists(eventId, userId);
        if (materialized == null) {
            return List.of();
        }
        /* 최근 MAX_COMMENTS개만 가져와 오래된 순으로 돌려준다(B-9) */
        final List<CommentResponse> latest = commentRepository.findAllByEventIdOrderByCreateDtDesc(materialized.getId(), Limit.of(MAX_COMMENTS)).stream()
                .map(CommentResponse::of)
                .collect(Collectors.toCollection(ArrayList::new));
        Collections.reverse(latest);
        return latest;
    }

    /* eventId가 가상 회차 ID면 댓글을 달기 전에 먼저 실체화(copy-on-write)한다 */
    @Transactional
    public CommentResponse createComment(final String eventId, final CommentCreateRequest request, final String userId) {
        final PlanEvent event = eventService.resolveOrMaterialize(eventId, userId);

        final PlanEventComment comment = PlanEventComment.builder()
                .id(UlidUtils.generate())
                .eventId(event.getId())
                .content(request.getContent())
                .build();
        commentRepository.save(comment);

        log.info("[CommentService] 댓글 생성 완료 - EventId: {}, User: {}", event.getId(), userId);
        return CommentResponse.of(comment);
    }

    @Transactional
    public void deleteComment(final String eventId, final String commentId, final String userId) {
        requireEventMembership(eventId, userId);

        final PlanEventComment comment = commentRepository.findById(commentId)
                .filter(c -> c.getEventId().equals(eventId))
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.COMMENT_NOT_FOUND));

        if (!comment.getCreator().equals(userId)) {
            throw new ZemnnniException(PlanErrorCode.COMMENT_AUTHOR_ONLY);
        }

        commentRepository.delete(comment);
        log.info("[CommentService] 댓글 삭제 완료 - CommentId: {}, User: {}", commentId, userId);
    }

    private void requireEventMembership(final String eventId, final String userId) {
        final PlanEvent event = eventRepository.findById(eventId)
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.EVENT_NOT_FOUND));
        calendarService.requireMembership(event.getCalendarId(), userId);
    }
}
