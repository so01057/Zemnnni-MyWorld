package com.zemnnni.plan.domain.event.repository;

import com.zemnnni.plan.domain.event.entity.PlanEventNotificationLog;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;

@Repository
public interface PlanEventNotificationLogRepository extends JpaRepository<PlanEventNotificationLog, String> {

    boolean existsByEventIdAndUserIdAndNotifiedDate(String eventId, String userId, LocalDate notifiedDate);

    @Modifying
    @Query("delete from PlanEventNotificationLog x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
