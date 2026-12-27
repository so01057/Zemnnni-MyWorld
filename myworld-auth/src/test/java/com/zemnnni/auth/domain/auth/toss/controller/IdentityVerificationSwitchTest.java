package com.zemnnni.auth.domain.auth.toss.controller;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.auth.toss.repository.TossVerificationRepository;
import com.zemnnni.auth.domain.auth.toss.service.TossVerificationService;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.common.exception.ExceptionHandlingAutoConfiguration;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.web.servlet.AutoConfigureMockMvc;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.context.runner.ApplicationContextRunner;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.test.web.servlet.MockMvc;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.mock;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : IdentityVerificationSwitchTest
 * @작성일 : 2026-12-26
 * @설명 : 본인 확인은 auth.identity-verification.enabled가 true일 때만 등록되고, 기본은 없는 경로와 같은 404다(T-89)
 */
class IdentityVerificationSwitchTest {

    private static final String SWITCH = "auth.identity-verification.enabled=";

    private final ApplicationContextRunner context = new ApplicationContextRunner()
            .withBean(TossVerificationRepository.class, () -> mock(TossVerificationRepository.class))
            .withBean(UserRepository.class, () -> mock(UserRepository.class))
            .withBean(UserRowLock.class, () -> mock(UserRowLock.class))
            .withBean(PlatformTransactionManager.class, () -> mock(PlatformTransactionManager.class))
            .withUserConfiguration(TossVerificationService.class, TossVerificationController.class);

    @Test
    @DisplayName("설정이 없거나 true가 아니면 컨트롤러도 서비스도 만들지 않는다")
    void nothingIsRegisteredByDefault() {
        context.run(c -> assertThat(c).doesNotHaveBean(TossVerificationController.class).doesNotHaveBean(TossVerificationService.class));
        for (String value : new String[] {"false", "", "yes"}) {
            context.withPropertyValues(SWITCH + value).run(c -> assertThat(c)
                    .doesNotHaveBean(TossVerificationController.class).doesNotHaveBean(TossVerificationService.class));
        }
    }

    @Test
    @DisplayName("설정이 true면 둘 다 만든다")
    void bothAreRegisteredWhenEnabled() {
        context.withPropertyValues(SWITCH + "true").run(c -> assertThat(c)
                .hasSingleBean(TossVerificationController.class).hasSingleBean(TossVerificationService.class));
    }

    @Nested
    @WebMvcTest(TossVerificationController.class)
    @AutoConfigureMockMvc(addFilters = false)
    @ImportAutoConfiguration(ExceptionHandlingAutoConfiguration.class)
    class Disabled {

        @Autowired
        private MockMvc mockMvc;

        @Test
        @DisplayName("꺼져 있으면(기본) 두 경로는 없는 경로와 같은 404다")
        void pathsAreNotFound() throws Exception {
            String code = "COMMON404";
            mockMvc.perform(post("/api/v1/auth/no-such-path"))
                    .andExpect(status().isNotFound()).andExpect(jsonPath("$.code").value(code));
            mockMvc.perform(post("/api/v1/auth/toss/request"))
                    .andExpect(status().isNotFound()).andExpect(jsonPath("$.code").value(code));
            mockMvc.perform(post("/api/v1/auth/toss/confirm").param("identityVerificationId", "iv-1"))
                    .andExpect(status().isNotFound()).andExpect(jsonPath("$.code").value(code));
        }
    }
}
