package com.zemnnni.plan.domain.calendar.repository;

import com.zemnnni.plan.domain.calendar.entity.PlanCalendar;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

@Repository
public interface PlanCalendarRepository extends JpaRepository<PlanCalendar, String> {

    Optional<PlanCalendar> findByInviteCode(String inviteCode);

    boolean existsByInviteCode(String inviteCode);
}
