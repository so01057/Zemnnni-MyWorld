package com.zemnnni.portfolio.domain.jobsync.dto;

import com.zemnnni.portfolio.domain.jobsync.entity.SyncHistory;
import lombok.*;

import java.time.format.DateTimeFormatter;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class SyncHistoryResponse {
    private String id;
    private String siteCode;
    private String siteName;
    private String status;
    private String message;
    private String createDt;

    public static SyncHistoryResponse of(SyncHistory h) {
        String dt = h.getCreateDt() != null
                ? h.getCreateDt().format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"))
                : "";
        return SyncHistoryResponse.builder()
                .id(h.getId())
                .siteCode(h.getSiteCode())
                .siteName(h.getSiteName())
                .status(h.getStatus())
                .message(h.getMessage())
                .createDt(dt)
                .build();
    }
}
