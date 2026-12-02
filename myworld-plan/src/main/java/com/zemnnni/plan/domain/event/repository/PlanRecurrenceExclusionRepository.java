package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceExclusion;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.util.List;

@Repository
public interface PlanRecurrenceExclusionRepository extends JpaRepository<PlanRecurrenceExclusion, String> {

    /* 여러 규칙을 한 번에 조회하는 캘린더 병합 조회(getEventsInRange)에서 사용 - 구간 내 제외 날짜만 가져옴 */
    List<PlanRecurrenceExclusion> findAllByRuleIdInAndExcludedDateBetween(List<String> ruleIds, LocalDate from, LocalDate to);

    boolean existsByRuleIdAndExcludedDate(String ruleId, LocalDate excludedDate);

    void deleteAllByRuleId(String ruleId);

    void deleteAllByRuleIdIn(List<String> ruleIds);
}
