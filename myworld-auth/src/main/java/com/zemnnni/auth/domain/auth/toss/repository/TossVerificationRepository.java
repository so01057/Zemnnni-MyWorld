package com.zemnnni.auth.domain.auth.toss.repository;

import com.zemnnni.auth.domain.auth.toss.entity.TossVerification;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.util.Optional;

@Repository
public interface TossVerificationRepository extends JpaRepository<TossVerification, String> {
    Optional<TossVerification> findByVerificationId(String verificationId);

    void deleteAllByUserId(String userId);
}
