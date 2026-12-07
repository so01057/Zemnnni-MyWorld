package com.zemnnni.portfolio.domain.membership.repository;

import com.zemnnni.portfolio.domain.membership.entity.ServiceMember;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;

import java.util.Optional;

public interface ServiceMemberRepository extends JpaRepository<ServiceMember, String> {

    Optional<ServiceMember> findByUserIdAndStatus(String userId, String status);

    long countByGrade(String grade);

    @Modifying
    @Query("delete from ServiceMember x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
