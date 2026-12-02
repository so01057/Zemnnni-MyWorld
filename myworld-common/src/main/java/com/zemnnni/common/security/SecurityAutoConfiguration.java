package com.zemnnni.common.security;

import com.zemnnni.common.auth.HeaderAuthenticationFilter;
import org.springframework.boot.autoconfigure.AutoConfiguration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnClass;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.context.annotation.Bean;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;

/**
 * 내부 서비스(gateway 제외) 공통 Spring Security 자동 설정.
 *
 * 역할 분담:
 *   - 게이트웨이 : JWT 검증, X-User-Id / X-User-Role 헤더 주입
 *   - 내부 서비스 : 헤더를 읽어 SecurityContext 등록, 엔드포인트별 @PreAuthorize 로 권한 제어
 *
 * 서비스가 자체 SecurityFilterChain 빈을 선언하면 이 설정은 비활성화된다.
 * (auth-service 는 OAuth2 로그인과 경로별 공개 설정 때문에 자체 SecurityConfig 를 유지)
 */
@AutoConfiguration
@EnableWebSecurity
@EnableMethodSecurity
@ConditionalOnClass(SecurityFilterChain.class)
@ConditionalOnWebApplication(type = ConditionalOnWebApplication.Type.SERVLET)
public class SecurityAutoConfiguration {

    @Bean
    @ConditionalOnMissingBean(SecurityFilterChain.class)
    public SecurityFilterChain internalServiceFilterChain(HttpSecurity http) throws Exception {
        http
            .csrf(AbstractHttpConfigurer::disable)
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.STATELESS))
            .cors(AbstractHttpConfigurer::disable)
            /* 게이트웨이가 edge 인증을 담당하므로 HTTP 레벨은 모두 허용.
               엔드포인트 인증은 @PreAuthorize("isAuthenticated()") 로 제어. */
            .authorizeHttpRequests(auth -> auth.anyRequest().permitAll())
            .addFilterBefore(new HeaderAuthenticationFilter(), UsernamePasswordAuthenticationFilter.class);

        return http.build();
    }
}
