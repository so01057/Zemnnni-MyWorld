package com.zemnnni.plan.domain.calendar.repository;

import com.zemnnni.plan.domain.calendar.entity.PlanCalendarMember;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository
public interface PlanCalendarMemberRepository extends JpaRepository<PlanCalendarMember, String> {

    List<PlanCalendarMember> findAllByCalendarId(String calendarId);

    List<PlanCalendarMember> findAllByCalendarIdIn(List<String> calendarIds);

    List<PlanCalendarMember> findAllByUserId(String userId);

    Optional<PlanCalendarMember> findByCalendarIdAndUserId(String calendarId, String userId);

    boolean existsByCalendarIdAndUserId(String calendarId, String userId);

    void deleteByCalendarIdAndUserId(String calendarId, String userId);

    void deleteAllByCalendarId(String calendarId);

    long countByCalendarId(String calendarId);
}
