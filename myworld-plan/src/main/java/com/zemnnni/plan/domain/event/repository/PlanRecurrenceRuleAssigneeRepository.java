package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRuleAssignee;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PlanRecurrenceRuleAssigneeRepository extends JpaRepository<PlanRecurrenceRuleAssignee, String> {

    List<PlanRecurrenceRuleAssignee> findAllByRuleId(String ruleId);

    List<PlanRecurrenceRuleAssignee> findAllByRuleIdIn(List<String> ruleIds);

    void deleteAllByRuleId(String ruleId);

    void deleteAllByRuleIdIn(List<String> ruleIds);

    /* 캘린더에서 나간 멤버를 그 캘린더의 모든 반복 규칙 담당자에서 뺀다. 남아 있으면 새로 실체화되는 회차에도 복사된다 */
    @Modifying
    @Query("DELETE FROM PlanRecurrenceRuleAssignee a WHERE a.userId = :userId AND a.ruleId IN (SELECT r.id FROM PlanRecurrenceRule r WHERE r.calendarId = :calendarId)")
    int deleteAllByCalendarIdAndUserId(@Param("calendarId") String calendarId, @Param("userId") String userId);

    @Modifying
    @Query("delete from PlanRecurrenceRuleAssignee x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
