package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanEventAssignee;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PlanEventAssigneeRepository extends JpaRepository<PlanEventAssignee, String> {

    List<PlanEventAssignee> findAllByEventId(String eventId);

    /* 목록 조회 시 이벤트마다 개별 쿼리(N+1)를 피하기 위한 일괄 조회 */
    List<PlanEventAssignee> findAllByEventIdIn(List<String> eventIds);

    void deleteAllByEventId(String eventId);

    void deleteAllByEventIdIn(List<String> eventIds);

    /* 캘린더에서 나간 멤버를 그 캘린더의 모든 일정 담당자에서 뺀다. 남아 있으면 마감·D-1 알림이 계속 간다 */
    @Modifying
    @Query("DELETE FROM PlanEventAssignee a WHERE a.userId = :userId AND a.eventId IN (SELECT e.id FROM PlanEvent e WHERE e.calendarId = :calendarId)")
    int deleteAllByCalendarIdAndUserId(@Param("calendarId") String calendarId, @Param("userId") String userId);

    @Modifying
    @Query("delete from PlanEventAssignee x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
