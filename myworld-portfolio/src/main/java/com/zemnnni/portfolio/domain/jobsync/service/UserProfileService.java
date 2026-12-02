package com.zemnnni.portfolio.domain.jobsync.service;

import com.zemnnni.portfolio.domain.jobsync.dto.UserProfileRequest;
import com.zemnnni.portfolio.domain.jobsync.dto.UserProfileResponse;
import com.zemnnni.portfolio.domain.jobsync.entity.UserProfile;
import com.zemnnni.portfolio.domain.jobsync.repository.UserProfileRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;

@Service
public class UserProfileService {

    private final UserProfileRepository userProfileRepository;

    public UserProfileService(UserProfileRepository userProfileRepository) {
        this.userProfileRepository = userProfileRepository;
    }

    @Transactional(readOnly = true)
    public UserProfileResponse getProfile(String userId) {
        return UserProfileResponse.of(userProfileRepository.findById(userId).orElse(null));
    }

    @Transactional
    public UserProfileResponse upsertProfile(String userId, UserProfileRequest request) {
        UserProfile profile = userProfileRepository.findById(userId)
                .map(existing -> {
                    existing.setSummary(request.getSummary());
                    existing.setModifyDt(LocalDateTime.now());
                    return existing;
                })
                .orElseGet(() -> {
                    UserProfile p = new UserProfile();
                    p.setUserId(userId);
                    p.setSummary(request.getSummary());
                    p.setCreateDt(LocalDateTime.now());
                    p.setModifyDt(LocalDateTime.now());
                    return p;
                });
        return UserProfileResponse.of(userProfileRepository.save(profile));
    }
}
