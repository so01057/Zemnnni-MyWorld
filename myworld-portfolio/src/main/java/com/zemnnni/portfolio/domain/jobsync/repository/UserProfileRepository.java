package com.zemnnni.portfolio.domain.jobsync.repository;

import com.zemnnni.portfolio.domain.jobsync.entity.UserProfile;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.repository.query.Param;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.stereotype.Repository;

@Repository
public interface UserProfileRepository extends JpaRepository<UserProfile, String> {

    @Modifying
    @Query("delete from UserProfile x where x.userId = :userId")
    int deleteAllByUserIdInBulk(@Param("userId") String userId);
}
