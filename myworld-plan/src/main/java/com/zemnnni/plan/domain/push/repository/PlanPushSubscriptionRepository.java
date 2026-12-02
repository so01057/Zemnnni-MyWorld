package com.zemnnni.plan.domain.push.repository;

import com.zemnnni.plan.domain.push.entity.PlanPushSubscription;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

@Repository
public interface PlanPushSubscriptionRepository extends JpaRepository<PlanPushSubscription, String> {

    List<PlanPushSubscription> findAllByUserId(String userId);

    Optional<PlanPushSubscription> findByEndpoint(String endpoint);
}
