package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PlanEventAssigneeRepository extends JpaRepository<PlanEventAssignee, String> {

    List<PlanEventAssignee> findAllByEventId(String eventId);

    /* 목록 조회 시 이벤트마다 개별 쿼리(N+1)를 피하기 위한 일괄 조회 */
    List<PlanEventAssignee> findAllByEventIdIn(List<String> eventIds);

    void deleteAllByEventId(String eventId);

    void deleteAllByEventIdIn(List<String> eventIds);
}
