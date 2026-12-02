package com.zemnnni.plan.domain.notification.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.notification.dto.NotificationResponse;
import com.zemnnni.plan.domain.notification.service.NotificationService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import java.util.Map;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/notifications")
public class NotificationController {

    private final NotificationService notificationService;

    public NotificationController(NotificationService notificationService) {
        this.notificationService = notificationService;
    }

    @GetMapping
    public ApiResponse<List<NotificationResponse>> getNotifications(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(notificationService.getNotifications(authUser.getId()));
    }

    @GetMapping("/unread-count")
    public ApiResponse<Map<String, Long>> getUnreadCount(@AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(Map.of("count", notificationService.getUnreadCount(authUser.getId())));
    }

    @PutMapping("/{id}/read")
    public ApiResponse<Void> markRead(
            @PathVariable("id") final String id,
            @AuthenticationPrincipal final AuthUser authUser) {
        notificationService.markRead(id, authUser.getId());
        return ApiResponse.success(null);
    }

    @PutMapping("/read-all")
    public ApiResponse<Void> markAllRead(@AuthenticationPrincipal final AuthUser authUser) {
        notificationService.markAllRead(authUser.getId());
        return ApiResponse.success(null);
    }

    /* 본인에게 샘플 알림을 즉시 보내 푸시가 실제로 어떻게 도착하는지 바로 확인할 수 있게 하는 테스트용 엔드포인트 */
    @PostMapping("/test")
    public ApiResponse<Void> sendTestNotification(@AuthenticationPrincipal final AuthUser authUser) {
        notificationService.notify(authUser.getId(), "테스트 알림", "푸시 알림이 이렇게 도착해요 🔔", null);
        return ApiResponse.success(null);
    }
}
