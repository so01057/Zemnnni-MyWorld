package com.zemnnni.plan.domain.todo.controller;

import com.zemnnni.common.response.ApiResponse;
import com.zemnnni.plan.domain.todo.dto.TodoCreateRequest;
import com.zemnnni.plan.domain.todo.dto.TodoResponse;
import com.zemnnni.plan.domain.todo.dto.TodoUpdateRequest;
import com.zemnnni.plan.domain.todo.service.TodoService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.web.bind.annotation.*;

import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import com.zemnnni.common.auth.AuthUser;

@Slf4j
@PreAuthorize("isAuthenticated()")
@RestController
@RequestMapping("/api/v1/plan/events/{eventId}/todos")
public class TodoController {

    private final TodoService todoService;

    public TodoController(TodoService todoService) {
        this.todoService = todoService;
    }

    @GetMapping
    public ApiResponse<List<TodoResponse>> getTodos(
            @PathVariable("eventId") final String eventId,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(todoService.getTodos(eventId, authUser.getId()));
    }

    @PostMapping
    public ApiResponse<TodoResponse> createTodo(
            @PathVariable("eventId") final String eventId,
            @RequestBody final TodoCreateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(todoService.createTodo(eventId, request, authUser.getId()));
    }

    @PutMapping("/{todoId}")
    public ApiResponse<TodoResponse> updateTodo(
            @PathVariable("eventId") final String eventId,
            @PathVariable("todoId") final String todoId,
            @RequestBody final TodoUpdateRequest request,
            @AuthenticationPrincipal final AuthUser authUser) {
        return ApiResponse.success(todoService.updateTodo(eventId, todoId, request, authUser.getId()));
    }

    @DeleteMapping("/{todoId}")
    public ApiResponse<Void> deleteTodo(
            @PathVariable("eventId") final String eventId,
            @PathVariable("todoId") final String todoId,
            @AuthenticationPrincipal final AuthUser authUser) {
        todoService.deleteTodo(eventId, todoId, authUser.getId());
        return ApiResponse.success(null);
    }
}
