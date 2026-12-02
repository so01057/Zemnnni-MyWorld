package com.zemnnni.auth.global;

import com.zemnnni.common.auth.AuthUser;
import com.zemnnni.common.security.SecurityAutoConfiguration;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.WebApplicationContextRunner;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.authentication.AuthenticationCredentialsNotFoundException;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.SecurityFilterChain;

import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : MethodSecurityActivationTest
 * @작성일 : 2026-10-22
 * @설명 : auth처럼 자체 SecurityFilterChain을 가진 서비스에서도 common의 SecurityAutoConfiguration이
 *        메서드 보안(@PreAuthorize)을 활성화하는지 검증 (A-2 TC-005).
 *        자동 구성의 기본 필터 체인 빈은 사용자 체인이 있으면 빠지지만, 클래스의 @EnableMethodSecurity는 적용되어야 한다.
 */
class MethodSecurityActivationTest {

    private final WebApplicationContextRunner runner = new WebApplicationContextRunner()
            .withConfiguration(AutoConfigurations.of(SecurityAutoConfiguration.class))
            .withUserConfiguration(OwnChainConfig.class, SecuredBean.class);

    @AfterEach
    void clearContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    @DisplayName("자체 필터 체인이 있어도 @PreAuthorize가 동작해 비로그인 호출을 거부한다")
    void preAuthorizeRejectsAnonymous() {
        runner.run(context -> {
            /* then: 사용자 체인 하나만 등록되고(자동 구성의 기본 체인은 빠짐) 메서드 보안이 적용된다 */
            assertThat(context).hasNotFailed();
            assertThat(context.getBeansOfType(SecurityFilterChain.class)).hasSize(1);
            SecuredBean bean = context.getBean(SecuredBean.class);
            assertThatThrownBy(bean::loginRequired).isInstanceOf(AuthenticationCredentialsNotFoundException.class);
        });
    }

    @Test
    @DisplayName("로그인한 사용자는 @PreAuthorize(isAuthenticated()) 메서드를 호출할 수 있다")
    void preAuthorizeAllowsLoggedIn() {
        runner.run(context -> {
            /* given */
            SecurityContextHolder.getContext().setAuthentication(new UsernamePasswordAuthenticationToken(
                    new AuthUser("01hqp15user000000000000000", "ROLE_USER"), null, List.of(new SimpleGrantedAuthority("ROLE_USER"))));

            /* when & then */
            assertThat(context.getBean(SecuredBean.class).loginRequired()).isEqualTo("ok");
        });
    }

    /* auth의 SecurityConfig처럼 서비스가 직접 선언하는 필터 체인 */
    @Configuration
    static class OwnChainConfig {
        @Bean
        SecurityFilterChain ownChain(HttpSecurity http) throws Exception {
            return http.authorizeHttpRequests(auth -> auth.anyRequest().permitAll()).build();
        }
    }

    static class SecuredBean {
        @PreAuthorize("isAuthenticated()")
        public String loginRequired() {
            return "ok";
        }
    }
}
