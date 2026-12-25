package com.zemnnni.auth.domain.portal.controller;

import com.zemnnni.auth.domain.portal.entity.PortalService;
import com.zemnnni.auth.domain.portal.repository.PortalServiceRepository;
import com.zemnnni.auth.domain.portal.service.PortalServiceService;
import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.exception.ExceptionHandlingAutoConfiguration;
import com.zemnnni.common.security.SecurityAutoConfiguration;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Import;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.request.RequestPostProcessor;

import java.util.List;

import static org.hamcrest.Matchers.contains;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : PortalServiceControllerTest
 * @작성일 : 2026-12-25
 * @설명 : 포털 서비스 목록의 권한 — 공개 경로는 all 값을 줘도 보이는 서비스만, 숨김 포함 전체(/all)는 관리자만 (T-70).
 *        서비스는 진짜를 쓰고 저장소만 흉내 내, 어느 조회가 불렸는지까지 본다.
 *        로그인 사용자는 UserControllerTest처럼 SecurityContext에 AuthUser를 넣어 흉내 낸다(보안 필터는 끈 슬라이스).
 *        운영과 같이 common의 SecurityAutoConfiguration으로 메서드 보안(@PreAuthorize)을 켜서 로그인 없는 호출의 401을 본다.
 */
@WebMvcTest(PortalServiceController.class)
@AutoConfigureMockMvc(addFilters = false)
@Import(PortalServiceService.class)
@ImportAutoConfiguration({ExceptionHandlingAutoConfiguration.class, SecurityAutoConfiguration.class})
class PortalServiceControllerTest {

    private static final String ADMIN_ID = "01hqp15admin00000000000000";
    private static final String USER_ID = "01hqp15user000000000000000";

    @Autowired
    private MockMvc mockMvc;

    @MockBean
    private PortalServiceRepository portalServiceRepository;

    private static RequestPostProcessor loginAs(final String userId, final String role) {
        return request -> {
            SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                    new AuthUser(userId, role), null, List.of(new SimpleGrantedAuthority(role))));
            return request;
        };
    }

    private static PortalService row(final String serviceKey, final String visibleYn) {
        return PortalService.builder().id("svc-" + serviceKey).serviceKey(serviceKey).name(serviceKey)
                .url("https://" + serviceKey + ".example.com").sortOrder(0).visibleYn(visibleYn).status("ACTIVE").build();
    }

    @BeforeEach
    void seedRows() {
        PortalService shown = row("shown", "Y");
        PortalService hidden = row("hidden", "N");
        given(portalServiceRepository.findAllByVisibleYnOrderBySortOrderAscNameAsc("Y")).willReturn(List.of(shown));
        given(portalServiceRepository.findAllByOrderBySortOrderAscNameAsc()).willReturn(List.of(shown, hidden));
    }

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("로그인 없이 공개 목록을 부르면 보이는 서비스만 받는다")
    void publicListReturnsVisibleOnly() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[*].serviceKey", contains("shown")));
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("로그인 없이 all=true를 붙여도 400이 아니라 보이는 서비스만 받는다")
    void publicListIgnoresAllParam() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services").param("all", "true"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[*].serviceKey", contains("shown")));
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("관리자가 공개 목록에 all=true를 붙여도 보이는 서비스만 받는다")
    void publicListIgnoresAllParamForAdmin() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services").param("all", "true").with(loginAs(ADMIN_ID, "ROLE_ADMIN")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[*].serviceKey", contains("shown")));
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("로그인 없이 전체 목록(/all)을 부르면 401이고 저장소를 읽지 않는다")
    void listAllRequiresLogin() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services/all"))
                .andExpect(status().isUnauthorized());
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("관리자가 아닌 사용자가 전체 목록(/all)을 부르면 ADMIN_REQUIRED(403)이고 저장소를 읽지 않는다")
    void listAllRejectsNonAdmin() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services/all").with(loginAs(USER_ID, "ROLE_USER")))
                .andExpect(status().isForbidden())
                .andExpect(jsonPath("$.code").value("AUTH007"));
        verify(portalServiceRepository, never()).findAllByOrderBySortOrderAscNameAsc();
    }

    @Test
    @DisplayName("관리자가 전체 목록(/all)을 부르면 숨긴 서비스까지 받는다")
    void listAllReturnsHiddenForAdmin() throws Exception {
        mockMvc.perform(get("/api/v1/portal/services/all").with(loginAs(ADMIN_ID, "ROLE_ADMIN")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[*].serviceKey", contains("shown", "hidden")))
                .andExpect(jsonPath("$.data[1].visibleYn").value("N"));
    }
}
