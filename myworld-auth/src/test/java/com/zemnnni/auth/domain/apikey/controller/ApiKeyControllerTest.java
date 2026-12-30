package com.zemnnni.auth.domain.apikey.controller;

import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateRequest;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyScopeResponse;
import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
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

import java.time.LocalDateTime;
import java.util.List;

import static org.hamcrest.Matchers.containsInAnyOrder;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.argThat;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.BDDMockito.given;
import static org.mockito.BDDMockito.willThrow;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyControllerTest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 API의 경로, 상태 코드, 응답 모양(T-159a). 보안 필터는 끄고 로그인 사용자를 직접 넣는다
 */
@WebMvcTest(ApiKeyController.class)
@AutoConfigureMockMvc(addFilters = false)
@ImportAutoConfiguration(ExceptionHandlingAutoConfiguration.class)
class ApiKeyControllerTest {

    private static final String PATH = "/api/v1/users/me/api-keys";
    private static final String USER_ID = "made-up-user";

    @Autowired private MockMvc mockMvc;
    @MockBean private ApiKeyService apiKeyService;

    private static RequestPostProcessor login() {
        return request -> {
            SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                    new AuthUser(USER_ID, "ROLE_USER"), null, List.of(new SimpleGrantedAuthority("ROLE_USER"))));
            return request;
        };
    }

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("만들면 201이고 답에 원문이 있다")
    void createReturns201() throws Exception {
        given(apiKeyService.create(eq(USER_ID), argThat((ApiKeyCreateRequest request) ->
                "내 PC".equals(request.getName()) && List.of("notify:send").equals(request.getScopes()))))
                .willReturn(new ApiKeyCreateResponse("key-1", "내 PC", "mwk_test", List.of("notify:send"), "made-up-raw"));

        mockMvc.perform(post(PATH).with(login()).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"name\":\"내 PC\",\"scopes\":[\"notify:send\"]}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.data.keys()", containsInAnyOrder("id", "name", "keyPrefix", "scopes", "key")))
                .andExpect(jsonPath("$.data.key").value("made-up-raw"));
    }

    @Test
    @DisplayName("목록에는 원문도 해시도 없다")
    void listHasNoKey() throws Exception {
        given(apiKeyService.getLiveKeys(USER_ID)).willReturn(List.of(new ApiKeyResponse("key-1", "내 PC", "mwk_test",
                List.of("notify:send"), LocalDateTime.of(2026, 12, 30, 1, 2, 3), null)));

        mockMvc.perform(get(PATH).with(login()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[0].keys()",
                        containsInAnyOrder("id", "name", "keyPrefix", "scopes", "createDt", "lastUsedDt")));
    }

    @Test
    @DisplayName("고를 수 있는 권한은 값과 설명이다")
    void scopes() throws Exception {
        given(apiKeyService.getScopes()).willReturn(List.of(new ApiKeyScopeResponse("notify:send", "내 알림 방에 알림 보내기")));

        mockMvc.perform(get(PATH + "/scopes").with(login()))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[0].scope").value("notify:send"))
                .andExpect(jsonPath("$.data[0].description").value("내 알림 방에 알림 보내기"));
    }

    @Test
    @DisplayName("상한을 넘으면 409 AUTH053, 모르는 권한은 400 AUTH055, 없는 키는 404 AUTH054")
    void errors() throws Exception {
        String body = "{\"name\":\"a\",\"scopes\":[\"x\"]}";
        given(apiKeyService.create(any(), any()))
                .willThrow(new ZemnnniException(AuthErrorCode.API_KEY_LIMIT_EXCEEDED, 10))
                .willThrow(new ZemnnniException(AuthErrorCode.API_KEY_SCOPE_UNKNOWN));
        willThrow(new ZemnnniException(AuthErrorCode.API_KEY_NOT_FOUND)).given(apiKeyService).revoke(USER_ID, "key-2");

        mockMvc.perform(post(PATH).with(login()).contentType(MediaType.APPLICATION_JSON).content(body))
                .andExpect(status().isConflict()).andExpect(jsonPath("$.code").value("AUTH053"));
        mockMvc.perform(post(PATH).with(login()).contentType(MediaType.APPLICATION_JSON).content(body))
                .andExpect(status().isBadRequest()).andExpect(jsonPath("$.code").value("AUTH055"));
        mockMvc.perform(delete(PATH + "/key-2").with(login()))
                .andExpect(status().isNotFound()).andExpect(jsonPath("$.code").value("AUTH054"));
        mockMvc.perform(delete(PATH + "/key-1").with(login())).andExpect(status().isOk());
    }
}
