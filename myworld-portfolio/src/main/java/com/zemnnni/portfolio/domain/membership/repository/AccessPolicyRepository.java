package com.zemnnni.portfolio.domain.membership.repository;

import com.zemnnni.portfolio.domain.membership.entity.AccessPolicy;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;

public interface AccessPolicyRepository extends JpaRepository<AccessPolicy, String> {

    List<AccessPolicy> findAllByOrderBySortOrderAsc();

    long countByRequiredGrade(String requiredGrade);
}
