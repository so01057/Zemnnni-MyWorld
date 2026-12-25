package com.zemnnni.auth.domain.auth.toss.controller;

import com.zemnnni.auth.domain.auth.toss.service.TossVerificationService;
import com.zemnnni.common.auth.AuthUser;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.test.web.servlet.MockMvc;

import java.util.List;
import java.util.Map;

import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : TossVerificationControllerTest
 * @작성일 : 2026-10-22
 * @설명 : 비로그인도 허용하는 본인인증 요청에서 @AuthenticationPrincipal AuthUser가 비로그인이면 null, 로그인이면 사용자 ID로 전달되는지 검증 (A-2 TC-003)
 */
@WebMvcTest(controllers = TossVerificationController.class, properties = "auth.identity-verification.enabled=true")
@AutoConfigureMockMvc(addFilters = false)
class TossVerificationControllerTest {

    @Autowired
    private MockMvc mockMvc;

    @MockBean
    private TossVerificationService tossService;

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("비로그인 본인인증 요청은 사용자 ID 없이(null) 서비스에 전달된다")
    void anonymousRequestPassesNullUserId() throws Exception {
        /* given */
        given(tossService.requestVerification(isNull(), isNull())).willReturn(Map.of("identityVerificationId", "iv-1"));

        /* when & then */
        mockMvc.perform(post("/api/v1/auth/toss/request"))
                .andExpect(status().isOk());
        verify(tossService).requestVerification(isNull(), isNull());
    }

    @Test
    @DisplayName("로그인한 사용자의 본인인증 요청은 principal의 사용자 ID로 서비스에 전달된다")
    void loggedInRequestPassesUserId() throws Exception {
        /* given */
        String userId = "01hqp15user000000000000000";
        UsernamePasswordAuthenticationToken login = new UsernamePasswordAuthenticationToken(
                new AuthUser(userId, "ROLE_USER"), null, List.of(new SimpleGrantedAuthority("ROLE_USER")));
        given(tossService.requestVerification(userId, null)).willReturn(Map.of("identityVerificationId", "iv-2"));

        /* when & then */
        mockMvc.perform(post("/api/v1/auth/toss/request").with(request -> {
                    SecurityContextHolder.getContext().setAuthentication(login);
                    return request;
                }))
                .andExpect(status().isOk());
        verify(tossService).requestVerification(userId, null);
    }
}
