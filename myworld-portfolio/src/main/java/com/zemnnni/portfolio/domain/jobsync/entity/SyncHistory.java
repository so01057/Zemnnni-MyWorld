package com.zemnnni.portfolio.domain.jobsync.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "pf_sync_history")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class SyncHistory {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(name = "site_code", nullable = false, length = 30)
    private String siteCode;

    @Column(name = "site_name", nullable = false, length = 50)
    private String siteName;

    @Column(name = "status", nullable = false, length = 20)
    private String status; /* RUNNING, SUCCESS, FAILED */

    @Column(columnDefinition = "TEXT")
    private String message;

    @Column(name = "create_dt")
    private LocalDateTime createDt;
}
