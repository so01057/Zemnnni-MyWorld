package com.zemnnni.plan.domain.membership.controller;

import com.zemnnni.common.security.SecurityAutoConfiguration;
import com.zemnnni.plan.domain.membership.service.ServiceMemberService;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Import;
import org.springframework.test.web.servlet.MockMvc;

import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : ServiceMemberControllerTest
 * @작성일 : 2026-10-22
 * @설명 : 공통 보안 자동 구성(헤더 인증 필터 + 메서드 보안)을 그대로 태워, 게이트웨이 헤더가 있으면 principal의 사용자 ID로
 *        처리되고 없으면 @PreAuthorize("isAuthenticated()")가 거부하는지 검증 (A-2 TC-005, plan 대표 컨트롤러)
 */
@WebMvcTest(ServiceMemberController.class)
@Import(SecurityAutoConfiguration.class)
class ServiceMemberControllerTest {

    private static final String USER_ID = "01hqp15user000000000000000";

    @Autowired
    private MockMvc mockMvc;

    @MockBean
    private ServiceMemberService serviceMemberService;

    @Test
    @DisplayName("게이트웨이 사용자 헤더가 있으면 principal의 사용자 ID로 정회원 여부를 조회한다")
    void loggedInUsesPrincipalId() throws Exception {
        /* given */
        given(serviceMemberService.isMember(USER_ID)).willReturn(true);

        /* when & then */
        mockMvc.perform(get("/api/v1/plan/membership/status")
                        .header("X-User-Id", USER_ID)
                        .header("X-User-Role", "USER"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data").value(true));
        verify(serviceMemberService).isMember(USER_ID);
    }

    @Test
    @DisplayName("사용자 헤더가 없으면 메서드 보안이 거부하고 서비스는 호출되지 않는다")
    void anonymousRejected() throws Exception {
        /* when & then */
        mockMvc.perform(get("/api/v1/plan/membership/status"))
                .andExpect(status().is4xxClientError());
        verifyNoInteractions(serviceMemberService);
    }
}
