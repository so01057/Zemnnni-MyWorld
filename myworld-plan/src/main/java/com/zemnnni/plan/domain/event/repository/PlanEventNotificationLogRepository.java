package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanEventNotificationLog;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;

@Repository
public interface PlanEventNotificationLogRepository extends JpaRepository<PlanEventNotificationLog, String> {

    boolean existsByEventIdAndUserIdAndNotifiedDate(String eventId, String userId, LocalDate notifiedDate);
}
