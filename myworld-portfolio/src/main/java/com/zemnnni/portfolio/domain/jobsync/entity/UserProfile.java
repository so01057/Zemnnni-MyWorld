package com.zemnnni.portfolio.domain.jobsync.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "pf_user_profile")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserProfile {

    @Id
    @Column(length = 26)
    private String userId; /* auth 서비스 사용자 ID (ULID) */

    @Column(columnDefinition = "TEXT")
    private String summary; /* 자기소개 */

    @Column(name = "create_dt")
    private LocalDateTime createDt;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
