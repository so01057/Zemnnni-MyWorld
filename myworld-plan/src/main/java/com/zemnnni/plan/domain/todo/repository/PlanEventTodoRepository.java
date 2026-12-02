package com.zemnnni.plan.domain.todo.repository;

import com.zemnnni.plan.domain.todo.entity.PlanEventTodo;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.util.List;

@Repository
public interface PlanEventTodoRepository extends JpaRepository<PlanEventTodo, String> {

    List<PlanEventTodo> findAllByEventIdOrderBySortOrderAsc(String eventId);

    long countByEventId(String eventId);

    void deleteAllByEventId(String eventId);

    void deleteAllByEventIdIn(List<String> eventIds);

    /* 마감일 알림 스케줄러용 - 완료 안 된 할 일 중 마감일이 지정된 날짜들(오늘/내일)에 걸린 것 조회 */
    List<PlanEventTodo> findAllByDoneYnAndDueDateIn(String doneYn, List<LocalDate> dueDates);
}
