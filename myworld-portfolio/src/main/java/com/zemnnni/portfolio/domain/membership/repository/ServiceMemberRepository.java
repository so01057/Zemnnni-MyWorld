package com.zemnnni.portfolio.domain.membership.repository;

import com.zemnnni.portfolio.domain.membership.entity.ServiceMember;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.Optional;

public interface ServiceMemberRepository extends JpaRepository<ServiceMember, String> {

    Optional<ServiceMember> findByUserIdAndStatus(String userId, String status);

    long countByGrade(String grade);
}
