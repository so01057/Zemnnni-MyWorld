package com.zemnnni.portfolio.domain.jobsync.dto;

import com.zemnnni.portfolio.domain.jobsync.entity.UserProfile;
import lombok.*;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserProfileResponse {
    private String summary;

    public static UserProfileResponse of(UserProfile p) {
        return UserProfileResponse.builder()
                .summary(p != null ? p.getSummary() : null)
                .build();
    }
}
