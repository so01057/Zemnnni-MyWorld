package com.zemnnni.auth.global.config;

import com.zemnnni.auth.domain.auth.oauth2.CustomOAuth2UserService;
import com.zemnnni.auth.domain.auth.oauth2.OAuth2AuthenticationFailureHandler;
import com.zemnnni.auth.domain.auth.oauth2.OAuth2AuthenticationSuccessHandler;
import com.zemnnni.common.auth.HeaderAuthenticationFilter;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;

@Configuration
@EnableWebSecurity
public class SecurityConfig {

    private final CustomOAuth2UserService customOAuth2UserService;
    private final OAuth2AuthenticationSuccessHandler successHandler;
    private final OAuth2AuthenticationFailureHandler failureHandler;
    private final ClientRegistrationRepository clientRegistrationRepository;

    public SecurityConfig(CustomOAuth2UserService customOAuth2UserService,
                          OAuth2AuthenticationSuccessHandler successHandler,
                          OAuth2AuthenticationFailureHandler failureHandler,
                          ClientRegistrationRepository clientRegistrationRepository) {
        this.customOAuth2UserService       = customOAuth2UserService;
        this.successHandler                = successHandler;
        this.failureHandler                = failureHandler;
        this.clientRegistrationRepository  = clientRegistrationRepository;
    }

    @Bean
    public SecurityFilterChain filterChain(HttpSecurity http) throws Exception {
        http
            .csrf(AbstractHttpConfigurer::disable)
            .httpBasic(AbstractHttpConfigurer::disable)
            .formLogin(AbstractHttpConfigurer::disable)
            /* OAuth2 플로우는 세션이 필요 (state 파라미터 보관) — IF_REQUIRED 로 변경 */
            .sessionManagement(s -> s.sessionCreationPolicy(SessionCreationPolicy.IF_REQUIRED))
            .cors(AbstractHttpConfigurer::disable)
            /* 미인증 요청: redirect 없이 401 JSON 반환 */
            .exceptionHandling(ex -> ex
                .authenticationEntryPoint((req, res, e) -> {
                    res.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
                    res.setContentType("application/json;charset=UTF-8");
                    res.getWriter().write("{\"success\":false,\"message\":\"인증이 필요합니다.\"}");
                })
            )
            .authorizeHttpRequests(auth -> auth
                /* 공개 엔드포인트 */
                .requestMatchers(HttpMethod.GET,  "/health").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/login").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/logout").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/silent").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/users").permitAll()
                .requestMatchers(HttpMethod.GET,  "/api/v1/users/check-exists").permitAll()
                /* OAuth2 플로우 엔드포인트 */
                .requestMatchers("/oauth2/**", "/login/oauth2/**").permitAll()
                /* Toss 본인인증 요청은 비로그인도 허용 (인증 완료 전 사용자) */
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/toss/request").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/toss/confirm").permitAll()
                /* OAuth pending 확인/가입 — pending token 기반이므로 JWT 없이 허용 */
                .requestMatchers(HttpMethod.GET,  "/api/v1/auth/oauth/pending/**").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/oauth/confirm/**").permitAll()
                .requestMatchers(HttpMethod.POST, "/api/v1/auth/oauth/register").permitAll()
                /* 포털 서비스 디렉터리 — 공개 조회만 허용, CRUD는 ADMIN */
                .requestMatchers(HttpMethod.GET,  "/api/v1/portal/services").permitAll()
                /* 관리자 전용 엔드포인트 — 게이트웨이에서 이미 JWT ADMIN 검증됨, 컨트롤러에서 역할 재확인 */
                .anyRequest().permitAll()
            )
            /* 게이트웨이가 JWT를 검증하고 넣어 준 X-User-* 헤더로 인증을 세운다. auth는 JWT를 직접 검증하지 않는다.
               auth 백엔드는 ClusterIP라 게이트웨이를 거치지 않고는 닿을 수 없다. */
            .addFilterBefore(new HeaderAuthenticationFilter(), UsernamePasswordAuthenticationFilter.class)
            /* OAuth2 소셜 로그인 설정 — 등록된 provider 있을 때만 활성화 */
            .oauth2Login(oauth2 -> {
                oauth2.clientRegistrationRepository(clientRegistrationRepository);
                oauth2.userInfoEndpoint(ui -> ui.userService(customOAuth2UserService));
                oauth2.successHandler(successHandler);
                oauth2.failureHandler(failureHandler);
            });

        return http.build();
    }

    @Bean
    public PasswordEncoder passwordEncoder() {
        return PasswordEncoderFactories.createDelegatingPasswordEncoder();
    }
}
