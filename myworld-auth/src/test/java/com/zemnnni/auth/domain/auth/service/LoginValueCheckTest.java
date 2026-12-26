package com.zemnnni.auth.domain.auth.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.auth.controller.AuthController;
import com.zemnnni.auth.domain.auth.dto.LoginRequest;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.GlobalExceptionHandler;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.mockito.Mockito;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.MediaType;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.ResultActions;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.Clock;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.clearInvocations;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : LoginValueCheckTest
 * @작성일 : 2026-12-25
 * @설명 : 로그인 요청의 값 검사(T-87). 메모리 DB(H2)에 실제 저장소와 AuthService, 실제 DelegatingPasswordEncoder를 올리고
 *        컨트롤러와 공통 예외 핸들러를 거친 응답을 본다. 값은 모두 지어낸 것이고 비밀번호는 실행 때 만든다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t87login;DB_CLOSE_DELAY=-1",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, LogoutTimeRecorder.class, UserRoleResolver.class, UserRowLock.class,
        LoginValueCheckTest.TestBeans.class})
class LoginValueCheckTest {

    private static final String LOGIN_URL = "/api/v1/auth/login";
    private static final String LOGIN_FAILED_CODE = "AUTH001";

    @TestConfiguration
    static class TestBeans {
        @Bean
        Clock clock() {
            return Clock.systemUTC();
        }

        @Bean
        PasswordEncoder passwordEncoder() {
            return Mockito.spy(PasswordEncoderFactories.createDelegatingPasswordEncoder());
        }
    }

    @Autowired private AuthService authService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private UserRepository userRepository;
    @Autowired private PasswordEncoder passwordEncoder;

    @MockBean private SystemSettingService settingService;
    @MockBean private StringRedisTemplate stringRedisTemplate;

    private final ObjectMapper objectMapper = new ObjectMapper();
    private MockMvc mockMvc;

    @BeforeEach
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        userRepository.deleteAll();
        mockMvc = MockMvcBuilders
                .standaloneSetup(new AuthController(authService, new AuthCookieWriter(refreshTokenService)))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
    }

    private static String madeUpPassword() {
        return "pw-" + UlidUtils.generate();
    }

    private User.UserBuilder<?, ?> activeUser() {
        return User.builder()
                .id(UlidUtils.generate())
                .nickname("t87")
                .status("ACTIVE")
                .useYn(YnUtils.Y);
    }

    private void saveSocialOnlyUsers(final int count) {
        for (int i = 0; i < count; i++) {
            userRepository.save(activeUser()
                    .authProvider(AuthProvider.GOOGLE)
                    .oauth2Id("social-" + UlidUtils.generate())
                    .build());
        }
    }

    private void saveWithdrawnUser() {
        userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .nickname("t87")
                .status(UserWithdrawalService.STATUS_DELETED)
                .useYn(YnUtils.N)
                .withdrawnDt(LocalDateTime.now())
                .build());
    }

    private ResultActions login(final Map<String, Object> body) throws Exception {
        return mockMvc.perform(post(LOGIN_URL)
                .contentType(MediaType.APPLICATION_JSON)
                .content(objectMapper.writeValueAsString(body)));
    }

    private void assertLoginFailed(final Map<String, Object> body) throws Exception {
        login(body)
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value(LOGIN_FAILED_CODE));
    }

    private static Map<String, Object> body(final String loginId, final String password) {
        Map<String, Object> body = new HashMap<>();
        body.put("loginId", loginId);
        body.put("password", password);
        return body;
    }

    private static List<Map<String, Object>> blankBodies() {
        String password = madeUpPassword();
        List<Map<String, Object>> bodies = new ArrayList<>();
        bodies.add(new HashMap<>());
        bodies.add(body(null, null));
        bodies.add(body("", ""));
        bodies.add(body("   ", "   "));
        bodies.add(body(null, password));
        bodies.add(body("", password));
        bodies.add(body("   ", password));
        bodies.add(body("t87-user", null));
        bodies.add(body("t87-user", ""));
        bodies.add(body("t87-user", "   "));
        bodies.add(Map.of("password", password));
        bodies.add(Map.of("loginId", "t87-user"));
        return bodies;
    }

    @ParameterizedTest(name = "[{index}]")
    @ValueSource(ints = {0, 1, 2})
    @DisplayName("값이 빈 로그인 요청은 로그인 실패로 응답한다")
    void blankRequestIsRejected(final int socialOnlyUsers) throws Exception {
        saveSocialOnlyUsers(socialOnlyUsers);

        for (Map<String, Object> body : blankBodies()) {
            assertLoginFailed(body);
        }
    }

    @ParameterizedTest(name = "[{index}]")
    @ValueSource(ints = {0, 1, 2})
    @DisplayName("탈퇴한 계정이 있어도 값이 빈 로그인 요청은 로그인 실패로 응답한다")
    void blankRequestIsRejectedWithWithdrawnUsers(final int socialOnlyUsers) throws Exception {
        saveSocialOnlyUsers(socialOnlyUsers);
        saveWithdrawnUser();
        saveWithdrawnUser();

        for (Map<String, Object> body : blankBodies()) {
            assertLoginFailed(body);
        }
    }

    @Test
    @DisplayName("비밀번호가 없는 계정은 비밀번호 로그인을 할 수 없다")
    void accountWithoutPasswordCannotLogin() throws Exception {
        userRepository.save(activeUser().loginId("t87-nopw").build());
        userRepository.save(activeUser().loginId("t87-emptypw").password("").build());
        saveSocialOnlyUsers(1);
        saveWithdrawnUser();

        for (String loginId : List.of("t87-nopw", "t87-emptypw")) {
            for (String password : new String[] {null, "", " ", "null", madeUpPassword()}) {
                assertLoginFailed(body(loginId, password));
            }
        }
    }

    @Test
    @DisplayName("저장된 비밀번호를 읽을 수 없는 계정의 로그인은 로그인 실패로 응답한다")
    void unreadableStoredPasswordIsRejected() throws Exception {
        userRepository.save(activeUser().loginId("t87-unreadable").password("not-an-encoded-value").build());

        assertLoginFailed(body("t87-unreadable", madeUpPassword()));
        assertLoginFailed(body("t87-unreadable", "not-an-encoded-value"));
    }

    @ParameterizedTest(name = "[{index}]")
    @ValueSource(ints = {0, 1, 2})
    @DisplayName("비밀번호가 있는 계정은 맞는 비밀번호로 로그인하고 틀린 비밀번호로는 실패한다")
    void normalAccountStillLogsIn(final int socialOnlyUsers) throws Exception {
        String password = madeUpPassword();
        User user = userRepository.save(activeUser()
                .loginId("t87-user")
                .password(passwordEncoder.encode(password))
                .build());
        saveSocialOnlyUsers(socialOnlyUsers);
        saveWithdrawnUser();

        login(body("t87-user", password))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data.accessToken").isNotEmpty())
                .andExpect(jsonPath("$.data.user.id").value(user.getId()));
        assertLoginFailed(body("t87-user", madeUpPassword()));
        assertLoginFailed(body("t87-unknown", password));
    }

    @Test
    @DisplayName("쓰지 않는 계정의 로그인 응답")
    void inactiveAccountResponse() throws Exception {
        String password = madeUpPassword();
        userRepository.save(activeUser()
                .loginId("t82-inactive")
                .password(passwordEncoder.encode(password))
                .useYn(YnUtils.N)
                .build());

        assertLoginFailed(body("t82-inactive", madeUpPassword()));
        login(body("t82-inactive", password))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("AUTH002"));
    }

    @Test
    @DisplayName("견줄 비밀번호가 없는 로그인 요청의 처리")
    void loginWithoutStoredPassword() throws Exception {
        userRepository.save(activeUser().loginId("t82-nopw").build());
        String password = madeUpPassword();

        for (String loginId : List.of("t82-unknown", "t82-nopw")) {
            clearInvocations(passwordEncoder);
            assertLoginFailed(body(loginId, password));
            verify(passwordEncoder, times(1)).matches(anyString(), anyString());
        }
    }

    @Test
    @DisplayName("로그인 요청의 길이·문자 검사")
    void loginValueShape() throws Exception {
        String password = madeUpPassword();
        userRepository.save(activeUser().loginId("t82-user").password(passwordEncoder.encode(password)).build());
        clearInvocations(passwordEncoder);

        assertLoginFailed(body("t82-user\u0000", password));
        assertLoginFailed(body("\u0000t82-user", password));
        assertLoginFailed(body("t82-user\n", password));
        assertLoginFailed(body("t82-user\u007f", password));
        assertLoginFailed(body("u".repeat(LoginRequest.LOGIN_ID_MAX_LENGTH + 1), password));
        assertLoginFailed(body("t82-user", "p".repeat(LoginRequest.PASSWORD_MAX_LENGTH + 1)));
        verify(passwordEncoder, times(0)).matches(anyString(), anyString());

        login(body("t82-user", password)).andExpect(status().isOk());
    }

    @Test
    @DisplayName("로그인의 비밀번호는 문자를 가리지 않고 상한 안의 길이면 견준다")
    void loginPasswordIsNotShapeChecked() throws Exception {
        String withControl = madeUpPassword() + "\u0000\u0085\n" + (char) 0x200B;
        String longPassword = madeUpPassword().repeat(40).substring(0, 300);
        String atLimit = "p".repeat(LoginRequest.PASSWORD_MAX_LENGTH);
        userRepository.save(activeUser().loginId("t82-control").password(passwordEncoder.encode(withControl)).build());
        userRepository.save(activeUser().loginId("t82-long").password(passwordEncoder.encode(longPassword)).build());
        clearInvocations(passwordEncoder);

        login(body("t82-control", withControl)).andExpect(status().isOk());
        login(body("t82-long", longPassword)).andExpect(status().isOk());
        assertLoginFailed(body("t82-long", atLimit));
        verify(passwordEncoder, times(3)).matches(anyString(), anyString());
    }
}
