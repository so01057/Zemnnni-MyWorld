package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRuleAssignee;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;

@Repository
public interface PlanRecurrenceRuleAssigneeRepository extends JpaRepository<PlanRecurrenceRuleAssignee, String> {

    List<PlanRecurrenceRuleAssignee> findAllByRuleId(String ruleId);

    List<PlanRecurrenceRuleAssignee> findAllByRuleIdIn(List<String> ruleIds);

    void deleteAllByRuleId(String ruleId);

    void deleteAllByRuleIdIn(List<String> ruleIds);
}
