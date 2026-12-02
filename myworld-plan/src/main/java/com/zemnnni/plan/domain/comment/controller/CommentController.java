package com.zemnnni.plan.domain.comment.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.comment.dto.CommentCreateRequest;
import com.zemnnni.plan.domain.comment.dto.CommentResponse;
import com.zemnnni.plan.domain.comment.service.CommentService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/events/{eventId}/comments")
public class CommentController {

    private final CommentService commentService;

    public CommentController(CommentService commentService) {
        this.commentService = commentService;
    }

    @GetMapping
    public ApiResponse<List<CommentResponse>> getComments(
            @PathVariable("eventId") final String eventId,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(commentService.getComments(eventId, authUser.getId()));
    }

    @PostMapping
    public ApiResponse<CommentResponse> createComment(
            @PathVariable("eventId") final String eventId,
            @RequestBody final CommentCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(commentService.createComment(eventId, request, authUser.getId()));
    }

    @DeleteMapping("/{commentId}")
    public ApiResponse<Void> deleteComment(
            @PathVariable("eventId") final String eventId,
            @PathVariable("commentId") final String commentId,
            @AuthenticationPrincipal final AuthUser authUser) {
        commentService.deleteComment(eventId, commentId, authUser.getId());
        return ApiResponse.success(null);
    }
}
