package com.zemnnni.portfolio.domain.jobsync.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.portfolio.domain.jobsync.dto.SyncHistoryResponse;
import com.zemnnni.portfolio.domain.jobsync.dto.UserProfileRequest;
import com.zemnnni.portfolio.domain.jobsync.dto.UserProfileResponse;
import com.zemnnni.portfolio.domain.jobsync.service.JobSyncService;
import com.zemnnni.portfolio.domain.jobsync.service.UserProfileService;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/job-sync")
public class JobSyncController {

    private final JobSyncService jobSyncService;
    private final UserProfileService userProfileService;

    public JobSyncController(JobSyncService jobSyncService, UserProfileService userProfileService) {
        this.jobSyncService = jobSyncService;
        this.userProfileService = userProfileService;
    }

    @GetMapping("/profile")
    public ApiResponse<UserProfileResponse> getProfile(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(userProfileService.getProfile(authUser.getId()));
    }

    @PutMapping("/profile")
    public ApiResponse<UserProfileResponse> upsertProfile(
            @RequestBody UserProfileRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(userProfileService.upsertProfile(authUser.getId(), request));
    }

    @GetMapping("/history")
    public ApiResponse<List<SyncHistoryResponse>> getHistory(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(jobSyncService.getHistory(authUser.getId()));
    }
}
