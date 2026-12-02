package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanEvent;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

@Repository
public interface PlanEventRepository extends JpaRepository<PlanEvent, String> {

    /* 지정된 캘린더들에서 [from, to] 구간과 겹치는 일정 조회 (겹침 조건: start <= to AND end >= from) */
    @Query("SELECT e FROM PlanEvent e "
         + "WHERE e.calendarId IN :calendarIds AND e.startDt <= :to AND e.endDt >= :from "
         + "ORDER BY e.startDt ASC")
    List<PlanEvent> findInRange(
            @Param("calendarIds") List<String> calendarIds,
            @Param("from") LocalDateTime from,
            @Param("to") LocalDateTime to);

    List<PlanEvent> findAllByCalendarId(String calendarId);

    /* D-1 일정 알림 대상 조회 - 특정 날짜(00:00~23:59:59)에 시작하는 일정. 가상 회차(미실체화 반복 일정)는
       DB row가 없어 대상에 포함되지 않는다 - 실체화된 override row와 단건/레거시 시리즈 일정만 대상 */
    List<PlanEvent> findAllByStartDtBetween(LocalDateTime from, LocalDateTime to);

    void deleteAllByCalendarId(String calendarId);

    /* 공휴일 변경 재조정 대상 후보 조회 - originalLocdate가 채워진(회피 옵션 사용) 회차만 대상 */
    List<PlanEvent> findAllByOriginalLocdateBetween(LocalDate from, LocalDate to);

    /* [레거시] 반복 일정 시리즈 전체 조회/삭제 - 같은 recurrenceGroupId를 공유하는 회차들 */
    List<PlanEvent> findAllByRecurrenceGroupId(String recurrenceGroupId);

    /* 규칙의 특정 패턴 슬롯(originalLocdate)이 이미 실체화(override)됐는지 조회 - 실체화 시 중복 생성 방지 */
    Optional<PlanEvent> findByRecurrenceRuleIdAndOriginalLocdate(String recurrenceRuleId, LocalDate originalLocdate);

    /* 규칙 시리즈 전체 삭제 시 정리 대상이 되는 override row 전부 조회 */
    List<PlanEvent> findAllByRecurrenceRuleId(String recurrenceRuleId);
}
