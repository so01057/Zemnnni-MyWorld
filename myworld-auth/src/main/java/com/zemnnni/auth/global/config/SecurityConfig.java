package com.zemnnni.auth.global.config;

import com.zemnnni.auth.domain.auth.controller.OAuthProviderController;
import com.zemnnni.auth.domain.auth.oauth2.CustomOAuth2UserService;
import com.zemnnni.auth.domain.auth.oauth2.DisabledOAuthProviderFilter;
import com.zemnnni.auth.domain.auth.oauth2.OAuth2AuthenticationFailureHandler;
import com.zemnnni.auth.domain.auth.oauth2.OAuth2AuthenticationSuccessHandler;
import com.zemnnni.auth.domain.auth.oauth2.OAuthProviderRegistry;
import com.zemnnni.common.auth.HeaderAuthenticationFilter;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.config.annotation.web.configurers.RequestCacheConfigurer;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.oauth2.client.web.OAuth2AuthorizationRequestRedirectFilter;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;
import org.springframework.security.web.context.RequestAttributeSecurityContextRepository;

@Configuration
@EnableWebSecurity
public class SecurityConfig {

    private final CustomOAuth2UserService customOAuth2UserService;
    private final OAuth2AuthenticationSuccessHandler successHandler;
    private final OAuth2AuthenticationFailureHandler failureHandler;
    private final OAuthProviderRegistry providerRegistry;
    private final String authUiUrl;

    public SecurityConfig(CustomOAuth2UserService customOAuth2UserService,
                          OAuth2AuthenticationSuccessHandler successHandler,
                          OAuth2AuthenticationFailureHandler failureHandler,
                          OAuthProviderRegistry providerRegistry,
                          @Value("${oauth2.auth-ui-url:https://auth.zemnnni.com}") String authUiUrl) {
        this.customOAuth2UserService       = customOAuth2UserService;
        this.successHandler                = successHandler;
        this.failureHandler                = failureHandler;
        this.providerRegistry              = providerRegistry;
        this.authUiUrl                     = authUiUrl;
    }

    @Bean
    public SecurityFilterChain filterChain(HttpSecurity http) throws Exception {
        http
            .csrf(AbstractHttpConfigurer::disable)
            .httpBasic(AbstractHttpConfigurer::disable)
            .formLogin(AbstractHttpConfigurer::disable)
            /* 로그인 상태를 서버 세션에 두지 않는다. 요청마다 게이트웨이의 헤더로 인증을 세운다.
               세션은 소셜 로그인을 시작할 때만 생긴다: 콜백이 올 때까지 Spring Security가 state를 세션에 둔다.
               sessionCreationPolicy는 쓰지 않는다. 쓰면 SessionManagementFilter가 들어와 요청마다 세션을 다룬다 */
            .securityContext(c -> c.securityContextRepository(new RequestAttributeSecurityContextRepository()))
            .requestCache(RequestCacheConfigurer::disable)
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
                /* 켜진 소셜 로그인 제공자의 이름 목록 — 로그인 화면이 로그인 전에 부른다 */
                .requestMatchers(HttpMethod.GET,  OAuthProviderController.PATH).permitAll()
                /* 본인 확인은 비로그인도 허용. 기본으로 꺼져 있어 컨트롤러가 없고 404다(auth.identity-verification.enabled) */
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
            /* 꺼졌거나 모르는 제공자로 소셜 로그인을 시작하면 Spring Security가 500을 보내기 전에 로그인 화면으로 돌려보낸다 */
            .addFilterBefore(new DisabledOAuthProviderFilter(providerRegistry, authUiUrl), OAuth2AuthorizationRequestRedirectFilter.class)
            /* OAuth2 소셜 로그인 설정 — 켜진 제공자가 없으면 목록이 비어 있다 */
            .oauth2Login(oauth2 -> {
                oauth2.clientRegistrationRepository(providerRegistry);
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
