package com.zemnnni.plan.domain.comment;

import com.zemnnni.plan.domain.calendar.service.CalendarService;
import com.zemnnni.plan.domain.comment.dto.CommentResponse;
import com.zemnnni.plan.domain.comment.entity.PlanEventComment;
import com.zemnnni.plan.domain.comment.repository.PlanEventCommentRepository;
import com.zemnnni.plan.domain.comment.service.CommentService;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.repository.PlanEventRepository;
import com.zemnnni.plan.domain.event.service.EventService;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.springframework.data.domain.Limit;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : CommentServiceLimitTest
 * @작성일 : 2026-12-02
 * @설명 : 일정 댓글은 최근 100개만 가져와 오래된 순으로 돌려주는지 검증 (B-9)
 */
@ExtendWith(MockitoExtension.class)
class CommentServiceLimitTest {

    private static final String EVENT_ID = "01hqp15event00000000000000";
    private static final String USER_ID = "01hqp15user000000000000000";

    @Mock
    private PlanEventCommentRepository commentRepository;

    @Mock
    private PlanEventRepository eventRepository;

    @Mock
    private CalendarService calendarService;

    @Mock
    private EventService eventService;

    @Test
    @DisplayName("최근 100개를 최신순으로 조회한 뒤 오래된 순으로 뒤집어 반환한다")
    void returnsLatestCommentsOldestFirst() {
        /* given */
        CommentService service = new CommentService(commentRepository, eventRepository, calendarService, eventService);
        given(eventService.findMaterializedIfExists(EVENT_ID, USER_ID)).willReturn(PlanEvent.builder().id(EVENT_ID).build());
        given(commentRepository.findAllByEventIdOrderByCreateDtDesc(EVENT_ID, Limit.of(100))).willReturn(List.of(
                PlanEventComment.builder().id("c3").eventId(EVENT_ID).content("셋").build(),
                PlanEventComment.builder().id("c2").eventId(EVENT_ID).content("둘").build(),
                PlanEventComment.builder().id("c1").eventId(EVENT_ID).content("하나").build()));

        /* when */
        List<CommentResponse> comments = service.getComments(EVENT_ID, USER_ID);

        /* then */
        assertThat(comments).extracting(CommentResponse::getId).containsExactly("c1", "c2", "c3");
    }
}
