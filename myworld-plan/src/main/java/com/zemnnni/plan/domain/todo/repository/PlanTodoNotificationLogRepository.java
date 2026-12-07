package com.zemnnni.plan.domain.todo.repository;

import com.zemnnni.plan.domain.todo.entity.PlanTodoNotificationLog;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;

@Repository
public interface PlanTodoNotificationLogRepository extends JpaRepository<PlanTodoNotificationLog, String> {

    boolean existsByTodoIdAndUserIdAndNotifiedDate(String todoId, String userId, LocalDate notifiedDate);

    @Modifying
    @Query("delete from PlanTodoNotificationLog x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
