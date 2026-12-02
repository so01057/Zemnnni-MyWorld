package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanRecurrenceRule;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.List;

@Repository
public interface PlanRecurrenceRuleRepository extends JpaRepository<PlanRecurrenceRule, String> {

    /* 지정 구간과 겹칠 가능성이 있는 활성 규칙만 조회 - 규칙 테이블은 row 수가 작아 항상 가벼운 조회.
       실제 회차 필터링(구간 내 후보 날짜 계산)은 RecurrenceExpansionService가 담당한다. */
    @Query("SELECT r FROM PlanRecurrenceRule r "
         + "WHERE r.calendarId IN :calendarIds AND r.anchorStartDt <= :to "
         + "AND (r.untilDate IS NULL OR r.untilDate >= :fromDate)")
    List<PlanRecurrenceRule> findActiveInRange(
            @Param("calendarIds") List<String> calendarIds,
            @Param("to") LocalDateTime to,
            @Param("fromDate") LocalDate fromDate);

    List<PlanRecurrenceRule> findAllByCalendarId(String calendarId);

    List<PlanRecurrenceRule> findAllByCalendarIdInOrderByAnchorStartDtDesc(List<String> calendarIds);

    void deleteAllByCalendarId(String calendarId);
}
