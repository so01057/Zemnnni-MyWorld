package com.zemnnni.plan.domain.todo.repository;

import com.zemnnni.plan.domain.todo.entity.PlanTodoNotificationLog;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.time.LocalDate;

@Repository
public interface PlanTodoNotificationLogRepository extends JpaRepository<PlanTodoNotificationLog, String> {

    boolean existsByTodoIdAndUserIdAndNotifiedDate(String todoId, String userId, LocalDate notifiedDate);
}
