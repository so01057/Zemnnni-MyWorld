package com.zemnnni.plan.domain.notification.repository;

import com.zemnnni.plan.domain.notification.entity.PlanNotification;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository
public interface PlanNotificationRepository extends JpaRepository<PlanNotification, String> {

    List<PlanNotification> findTop30ByUserIdOrderByCreateDtDesc(String userId);

    long countByUserIdAndReadYn(String userId, String readYn);

    Optional<PlanNotification> findByIdAndUserId(String id, String userId);

    List<PlanNotification> findAllByUserIdAndReadYn(String userId, String readYn);

    @Modifying
    @Query("delete from PlanNotification x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
