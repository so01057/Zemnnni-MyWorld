/**
 * @작성자 : jaemin.shin
 * @파일명 : UserControllerTest
 * @작성일 : 2026-06-02
 * @설명 : UserController의 API 노출 및 Json 데이터 흐름 슬라이스 테스트 클래스 (전체 조회, 가입, 등급변경, Y/N 반전, 추방 검증 완비)
 */
package com.zemnnni.auth.domain.user.controller;

import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.PageImpl;
import com.zemnnni.common.response.PageResponse;
import com.zemnnni.auth.domain.user.dto.UserSummaryResponse;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.user.dto.UserCreateRequest;
import com.zemnnni.auth.domain.user.dto.UserDetailResponse;
import com.zemnnni.auth.domain.user.service.UserService;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ExceptionHandlingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.http.MediaType;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.request.RequestPostProcessor;

import java.util.List;

import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/* 컨트롤러의 요청/응답 흐름만 검증하는 슬라이스 테스트 - 로그인 사용자는 SecurityContext에 AuthUser principal을 넣어 시뮬레이션하고
   (운영에서는 HeaderAuthenticationFilter가 같은 형태로 등록), 슬라이스에 기본 적용되는 Spring Security 필터(미인증 401, CSRF 403)는 끈다 */
@WebMvcTest(UserController.class)
@AutoConfigureMockMvc(addFilters = false)
@ImportAutoConfiguration(ExceptionHandlingAutoConfiguration.class)
class UserControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @Autowired
    private ObjectMapper objectMapper;

    @MockBean
    private UserService userService;

    @MockBean
    private UserWithdrawalService userWithdrawalService;

    private static final String ADMIN_ID = "01hqp15admin00000000000000";

    /* 게이트웨이 헤더로 HeaderAuthenticationFilter가 만드는 것과 같은 인증 객체를 요청 처리 전에 SecurityContext에 넣는다
       (보안 필터를 끈 슬라이스라 MockMvc가 같은 스레드에서 컨트롤러를 호출하므로 그대로 보인다) */
    private static RequestPostProcessor loginAs(final String userId, final String role) {
        return request -> {
            SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                    new AuthUser(userId, role), null, List.of(new SimpleGrantedAuthority(role))));
            return request;
        };
    }

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("회원 ID 조회 시 Mock 응답을 읽어와 공통 ApiResponse 규격에 맞게 200 OK를 반환한다")
    void findUser_Success() throws Exception {
        /* given */
        UserDetailResponse mockResponse = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .nickname("투자천재")
                .status("ACTIVE")
                .useYn("Y")
                .role("USER")
                .build();

        given(userService.findUserById("01hqp15abcde1234567890efgh"))
                .willReturn(mockResponse);

        /* when & then */
        mockMvc.perform(get("/api/v1/users/{id}", "01hqp15abcde1234567890efgh")
                        .with(loginAs("01hqp15abcde1234567890efgh", "ROLE_USER")) /* 본인 로그인 */
                        .accept(MediaType.APPLICATION_JSON))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.loginId").value("testuser"))
                .andExpect(jsonPath("$.data.nickname").value("투자천재"));
    }

    @Test
    @DisplayName("회원 가입 API 호출 시 정상 처리되어 성공한 DTO와 함께 ApiResponse를 반환한다")
    void registerUser_Success() throws Exception {
        /* given */
        UserCreateRequest request = new UserCreateRequest("newuser", "securepwd", "주린이");

        UserDetailResponse mockResponse = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("newuser")
                .nickname("주린이")
                .status("ACTIVE")
                .useYn("Y")
                .role("USER")
                .build();

        given(userService.registerUser(anyString(), anyString(), anyString()))
                .willReturn(mockResponse);

        /* when & then */
        mockMvc.perform(post("/api/v1/users")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(objectMapper.writeValueAsString(request)))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.loginId").value("newuser"))
                .andExpect(jsonPath("$.data.status").value("ACTIVE"));
    }

    @Test
    @DisplayName("회원 목록 조회 시 page·size·keyword를 넘기고 페이지 응답(items·page·totalElements)을 200 OK로 반환한다")
    void findUsers_Success() throws Exception {
        /* given */
        UserDetailResponse user1 = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890ef01")
                .loginId("user1")
                .nickname("투자고수")
                .status("ACTIVE")
                .useYn("Y")
                .role("ADMIN")
                .build();

        UserDetailResponse user2 = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890ef02")
                .loginId("user2")
                .nickname("주린이")
                .status("ACTIVE")
                .useYn("N")
                .role("USER")
                .build();

        given(userService.findUsers(1, 2, "user"))
                .willReturn(PageResponse.of(new PageImpl<>(List.of(user1, user2), PageRequest.of(1, 2), 5), u -> u));

        /* when & then */
        mockMvc.perform(get("/api/v1/users")
                        .param("page", "1")
                        .param("size", "2")
                        .param("keyword", "user")
                        .with(loginAs(ADMIN_ID, "ROLE_ADMIN"))
                        .accept(MediaType.APPLICATION_JSON))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.items[0].loginId").value("user1"))
                .andExpect(jsonPath("$.data.items[0].role").value("ADMIN"))
                .andExpect(jsonPath("$.data.items[1].useYn").value("N"))
                .andExpect(jsonPath("$.data.page").value(1))
                .andExpect(jsonPath("$.data.size").value(2))
                .andExpect(jsonPath("$.data.totalElements").value(5))
                .andExpect(jsonPath("$.data.totalPages").value(3))
                .andExpect(jsonPath("$.data.hasNext").value(true));
    }

    @Test
    @DisplayName("관리자는 계정 수 집계를 조회하고, 일반 사용자는 403으로 막힌다")
    void summary_AdminOnly() throws Exception {
        /* given */
        given(userService.getSummary()).willReturn(new UserSummaryResponse(10, 8, 2));

        /* when & then */
        mockMvc.perform(get("/api/v1/users/summary").with(loginAs(ADMIN_ID, "ROLE_ADMIN")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.total").value(10))
                .andExpect(jsonPath("$.data.active").value(8))
                .andExpect(jsonPath("$.data.admin").value(2));
        mockMvc.perform(get("/api/v1/users/summary").with(loginAs("01hqp15abcde1234567890efgh", "ROLE_USER")))
                .andExpect(status().isForbidden());
    }

    @Test
    @DisplayName("특정 회원의 권한 등급을 동적으로 변경하는 API 호출 시 200 OK와 함께 변경된 DTO를 반환한다")
    void changeRole_Success() throws Exception {
        /* given */
        UserDetailResponse mockResponse = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .nickname("투자천재")
                .status("ACTIVE")
                .useYn("Y")
                .role("ADMIN")
                .build();

        given(userService.changeRole("01hqp15abcde1234567890efgh", "ADMIN", ADMIN_ID))
                .willReturn(mockResponse);

        /* when & then */
        mockMvc.perform(patch("/api/v1/users/{id}/role", "01hqp15abcde1234567890efgh")
                        .with(loginAs(ADMIN_ID, "ROLE_ADMIN"))
                        .param("role", "ADMIN")
                        .accept(MediaType.APPLICATION_JSON))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.role").value("ADMIN"));
    }

    @Test
    @DisplayName("특정 회원의 계정 사용여부 상태를 토글 반전시키는 API 호출 시 200 OK와 함께 토글 결과 DTO를 반환한다")
    void toggleStatus_Success() throws Exception {
        /* given */
        UserDetailResponse mockResponse = UserDetailResponse.builder()
                .id("01hqp15abcde1234567890efgh")
                .loginId("testuser")
                .nickname("투자천재")
                .status("ACTIVE")
                .useYn("N") /* Y에서 N으로 반전됨 */
                .role("USER")
                .build();

        given(userService.toggleStatus("01hqp15abcde1234567890efgh", ADMIN_ID))
                .willReturn(mockResponse);

        /* when & then */
        mockMvc.perform(patch("/api/v1/users/{id}/toggle-status", "01hqp15abcde1234567890efgh")
                        .with(loginAs(ADMIN_ID, "ROLE_ADMIN"))
                        .accept(MediaType.APPLICATION_JSON))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.useYn").value("N"));
    }

    @Test
    @DisplayName("관리자가 특정 회원을 탈퇴시키면 200 OK를 반환한다")
    void deleteUser_Success() throws Exception {
        mockMvc.perform(delete("/api/v1/users/{id}", "01hqp15abcde1234567890efgh")
                        .with(loginAs(ADMIN_ID, "ROLE_ADMIN"))
                        .accept(MediaType.APPLICATION_JSON))
                .andExpect(status().isOk());

        verify(userWithdrawalService).withdrawByAdmin("01hqp15abcde1234567890efgh", ADMIN_ID);
    }

    @Test
    @DisplayName("자기 계정과 마지막 관리자를 바꾸지 못한 답은 409와 정해진 코드다")
    void adminRulesAnswerConflict() throws Exception {
        willThrow(new ZemnnniException(AuthErrorCode.OWN_ACCOUNT_CHANGE_NOT_ALLOWED))
                .given(userWithdrawalService).withdrawByAdmin(ADMIN_ID, ADMIN_ID);
        given(userService.toggleStatus("01hqp15abcde1234567890efgh", ADMIN_ID))
                .willThrow(new ZemnnniException(AuthErrorCode.LAST_ADMIN_REQUIRED));

        mockMvc.perform(delete("/api/v1/users/{id}", ADMIN_ID).with(loginAs(ADMIN_ID, "ROLE_ADMIN")))
                .andExpect(status().isConflict())
                .andExpect(jsonPath("$.code").value("AUTH051"));
        mockMvc.perform(patch("/api/v1/users/{id}/toggle-status", "01hqp15abcde1234567890efgh")
                        .with(loginAs(ADMIN_ID, "ROLE_ADMIN")))
                .andExpect(status().isConflict())
                .andExpect(jsonPath("$.code").value("AUTH052"));
    }



    @Test
    @DisplayName("관리자가 아닌 사용자가 회원 전체 조회를 요청하면 403으로 막힌다")
    void findUsers_NonAdmin_Forbidden() throws Exception {
        mockMvc.perform(get("/api/v1/users")
                        .with(loginAs("01hqp15abcde1234567890efgh", "ROLE_USER")))
                .andExpect(status().isForbidden());
    }

    @Test
    @DisplayName("다른 회원의 상세 정보를 요청하면 403으로 막힌다")
    void findUser_OtherUser_Forbidden() throws Exception {
        mockMvc.perform(get("/api/v1/users/{id}", "01hqp15someoneelse000000000")
                        .with(loginAs("01hqp15abcde1234567890efgh", "ROLE_USER")))
                .andExpect(status().isForbidden());
    }
}
