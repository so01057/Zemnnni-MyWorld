/* ==========================================================================
   [myworld-plan] 일정 체크리스트(할 일) 비즈니스 로직 처리 클래스 (TodoService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.todo.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.event.entity.PlanEvent;
import com.zemnnni.plan.domain.event.service.EventService;
import com.zemnnni.plan.domain.todo.dto.TodoCreateRequest;
import com.zemnnni.plan.domain.todo.dto.TodoResponse;
import com.zemnnni.plan.domain.todo.dto.TodoUpdateRequest;
import com.zemnnni.plan.domain.todo.entity.PlanEventTodo;
import com.zemnnni.plan.domain.todo.repository.PlanEventTodoRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.stream.Collectors;

@Slf4j
@Service
@Transactional(readOnly = true)
public class TodoService {

    private final PlanEventTodoRepository todoRepository;
    private final EventService eventService;

    /* 수동 생성자 주입 강제 표준 준수 */
    public TodoService(PlanEventTodoRepository todoRepository, EventService eventService) {
        this.todoRepository = todoRepository;
        this.eventService   = eventService;
    }

    /* eventId가 아직 실체화되지 않은 반복 회차 가상 ID면(=체크리스트가 있을 수 없음) side effect 없이 빈 목록만 반환 */
    public List<TodoResponse> getTodos(final String eventId, final String userId) {
        final PlanEvent materialized = eventService.findMaterializedIfExists(eventId, userId);
        if (materialized == null) {
            return List.of();
        }
        return todoRepository.findAllByEventIdOrderBySortOrderAsc(materialized.getId()).stream()
                .map(TodoResponse::of)
                .collect(Collectors.toList());
    }

    /* eventId가 가상 회차 ID면 항목을 추가하기 전에 먼저 실체화(copy-on-write)한다 - 댓글과 동일한 패턴 */
    @Transactional
    public TodoResponse createTodo(final String eventId, final TodoCreateRequest request, final String userId) {
        final PlanEvent event = eventService.resolveOrMaterialize(eventId, userId);
        final int nextOrder = (int) todoRepository.countByEventId(event.getId());

        final PlanEventTodo todo = PlanEventTodo.builder()
                .id(UlidUtils.generate())
                .eventId(event.getId())
                .content(request.getContent())
                .doneYn(YnUtils.N)
                .sortOrder(nextOrder)
                .dueDate(request.getDueDate())
                .build();
        todoRepository.save(todo);

        log.info("[TodoService] 할 일 생성 완료 - EventId: {}, User: {}", event.getId(), userId);
        return TodoResponse.of(todo);
    }

    /* 체크리스트는 캘린더 멤버 공용 협업 항목이라 작성자 본인 제한 없이 아무 멤버나 내용/완료 여부를 고칠 수 있다
       (일정 제목/메모를 아무 멤버나 수정할 수 있는 것과 동일한 기준) */
    @Transactional
    public TodoResponse updateTodo(final String eventId, final String todoId, final TodoUpdateRequest request, final String userId) {
        final PlanEvent event = eventService.resolveOrMaterialize(eventId, userId);
        final PlanEventTodo todo = findTodo(todoId, event.getId());

        if (request.getContent() != null) {
            todo.setContent(request.getContent());
        }
        if (request.getDoneYn() != null) {
            todo.setDoneYn(request.getDoneYn());
        }
        todoRepository.save(todo);

        log.info("[TodoService] 할 일 수정 완료 - TodoId: {}, User: {}", todoId, userId);
        return TodoResponse.of(todo);
    }

    @Transactional
    public void deleteTodo(final String eventId, final String todoId, final String userId) {
        final PlanEvent event = eventService.resolveOrMaterialize(eventId, userId);
        final PlanEventTodo todo = findTodo(todoId, event.getId());
        todoRepository.delete(todo);
        log.info("[TodoService] 할 일 삭제 완료 - TodoId: {}, User: {}", todoId, userId);
    }

    private PlanEventTodo findTodo(final String todoId, final String eventId) {
        return todoRepository.findById(todoId)
                .filter(t -> t.getEventId().equals(eventId))
                .orElseThrow(() -> new ZemnnniException(PlanErrorCode.TODO_NOT_FOUND));
    }
}
