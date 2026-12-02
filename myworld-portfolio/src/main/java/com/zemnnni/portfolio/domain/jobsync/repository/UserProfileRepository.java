package com.zemnnni.portfolio.domain.jobsync.repository;

import com.zemnnni.portfolio.domain.jobsync.entity.UserProfile;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

@Repository
public interface UserProfileRepository extends JpaRepository<UserProfile, String> {
}
