package com.zemnnni.auth.domain.user.repository;

import com.zemnnni.auth.domain.user.entity.UserOauth;
import org.springframework.data.jpa.repository.JpaRepository;

import java.util.List;
import java.util.Optional;

public interface UserOauthRepository extends JpaRepository<UserOauth, String> {
    Optional<UserOauth> findByProviderAndProviderUid(String provider, String providerUid);
    List<UserOauth> findAllByUserId(String userId);
    boolean existsByUserIdAndProvider(String userId, String provider);
    void deleteAllByUserId(String userId);
}
