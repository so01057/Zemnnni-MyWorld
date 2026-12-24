package com.zemnnni.auth.domain.auth.repository;

import com.zemnnni.auth.domain.auth.entity.RefreshToken;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.stereotype.Repository;

import java.time.LocalDateTime;
import java.util.List;
import java.util.Optional;

@Repository
public interface RefreshTokenRepository extends JpaRepository<RefreshToken, String> {

    Optional<RefreshToken> findByTokenHash(String tokenHash);

    List<RefreshToken> findAllByUserIdAndRevokedYn(String userId, String revokedYn);

    List<RefreshToken> findAllByUserIdAndRotatedDtAfter(String userId, LocalDateTime rotatedDt);
    void deleteAllByUserId(String userId);
}
