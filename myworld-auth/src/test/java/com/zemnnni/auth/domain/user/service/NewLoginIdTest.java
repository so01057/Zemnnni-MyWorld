package com.zemnnni.auth.domain.user.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.apikey.service.ApiKeyService;
import com.zemnnni.auth.domain.auth.controller.AuthController;
import com.zemnnni.auth.domain.auth.service.AuthService;
import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.controller.UserController;
import com.zemnnni.auth.domain.user.entity.Role;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.RoleRepository;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.GlobalExceptionHandler;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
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
import java.util.List;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.clearInvocations;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * @작성자 : zemnnni
 * @파일명 : NewLoginIdTest
 * @작성일 : 2026-12-26
 * @설명 : 새 아이디의 글자와 길이, 대소문자만 다른 겹침, 기존 아이디의 로그인(T-95a). 메모리 DB(H2)에 실제 저장소와 서비스를 올리고
 *        컨트롤러와 공통 예외 핸들러를 거친 응답을 본다. 값은 모두 지어낸 것이고 비밀번호는 실행 때 만든다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t95loginid;DB_CLOSE_DELAY=-1",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LoginAttemptLimiter.class, LogoutTimeRecorder.class, UserService.class,
        UserRoleResolver.class, UserRowLock.class, LastAdminGuard.class, NewLoginIdTest.TestBeans.class})
class NewLoginIdTest {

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
    @Autowired private UserService userService;
    @Autowired private RefreshTokenService refreshTokenService;
    @Autowired private UserRepository userRepository;
    @Autowired private RoleRepository roleRepository;
    @Autowired private UserRoleRepository userRoleRepository;
    @Autowired private UserPreferenceRepository userPreferenceRepository;
    @Autowired private PasswordEncoder passwordEncoder;

    @MockBean private SystemSettingService settingService;
    @MockBean private StringRedisTemplate stringRedisTemplate;
    @MockBean private UserWithdrawalService userWithdrawalService;
    @MockBean private ApiKeyService apiKeyService;

    private final ObjectMapper objectMapper = new ObjectMapper();
    private MockMvc mockMvc;

    @BeforeEach
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        userPreferenceRepository.deleteAll();
        userRoleRepository.deleteAll();
        userRepository.deleteAll();
        roleRepository.deleteAll();
        roleRepository.save(Role.builder().id(UlidUtils.generate()).roleName("ROLE_USER").build());
        mockMvc = MockMvcBuilders
                .standaloneSetup(new AuthController(authService, new AuthCookieWriter(refreshTokenService)),
                        new UserController(userService, userWithdrawalService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
    }

    private static String madeUpPassword() {
        return "pw-" + UlidUtils.generate();
    }

    private ResultActions postJson(final String url, final Map<String, String> body) throws Exception {
        return mockMvc.perform(post(url).contentType(MediaType.APPLICATION_JSON).content(objectMapper.writeValueAsString(body)));
    }

    private ResultActions register(final String loginId, final String password) throws Exception {
        return postJson("/api/v1/users", Map.of("loginId", loginId, "password", password, "nickname", "t95"));
    }

    private ResultActions login(final String loginId, final String password) throws Exception {
        return postJson("/api/v1/auth/login", Map.of("loginId", loginId, "password", password));
    }

    private ResultActions checkExists(final String loginId) throws Exception {
        return mockMvc.perform(get("/api/v1/users/check-exists").param("loginId", loginId));
    }

    /* 규칙이 생기기 전에 만든 계정 */
    private User saveExisting(final String loginId, final String password) {
        return userRepository.save(User.builder()
                .id(UlidUtils.generate())
                .loginId(loginId)
                .password(passwordEncoder.encode(password))
                .nickname("t95")
                .status("ACTIVE")
                .useYn(YnUtils.Y)
                .build());
    }

    @Test
    @DisplayName("대문자로 적은 새 아이디는 소문자로 저장하고, 대문자로 적어도 로그인된다")
    void upperCaseIsSavedInLowerCase() throws Exception {
        String password = madeUpPassword();

        register("T95-New.User_1", password).andExpect(status().isOk()).andExpect(jsonPath("$.data.loginId").value("t95-new.user_1"));

        assertThat(userRepository.findAll()).extracting(User::getLoginId).containsExactly("t95-new.user_1");
        for (String typed : List.of("t95-new.user_1", "T95-New.User_1", "T95-NEW.USER_1")) {
            login(typed, password).andExpect(status().isOk()).andExpect(jsonPath("$.data.user.loginId").value("t95-new.user_1"));
        }
    }

    @Test
    @DisplayName("새 아이디로 쓸 수 없는 값은 가입과 아이디 중복 확인이 같은 400으로 거절한다")
    void rejectedValues() throws Exception {
        Map<String, String> rejected = Map.of(
                "abc", "AUTH049",
                "a".repeat(31), "AUTH046",
                "지어낸아이디", "AUTH047",
                " t95user", "AUTH047",
                "t95user ", "AUTH047",
                "t95" + (char) 0xFF41 + "user", "AUTH047",
                "t95" + (char) 0x212A + "user", "AUTH047");
        for (Map.Entry<String, String> entry : rejected.entrySet()) {
            register(entry.getKey(), madeUpPassword())
                    .andExpect(status().isBadRequest()).andExpect(jsonPath("$.code").value(entry.getValue()));
            checkExists(entry.getKey())
                    .andExpect(status().isBadRequest()).andExpect(jsonPath("$.code").value(entry.getValue()));
        }
        assertThat(userRepository.count()).isZero();
    }

    @Test
    @DisplayName("4자와 30자인 새 아이디는 받는다")
    void lengthLimits() throws Exception {
        for (String loginId : List.of("a".repeat(4), "b".repeat(30))) {
            checkExists(loginId).andExpect(status().isOk()).andExpect(jsonPath("$.data").value(false));
            register(loginId, madeUpPassword()).andExpect(status().isOk());
            checkExists(loginId).andExpect(status().isOk()).andExpect(jsonPath("$.data").value(true));
        }
    }

    @Test
    @DisplayName("이미 있는 아이디와 대소문자만 다른 아이디는 겹친 것으로 본다")
    void caseOnlyDifferenceIsDuplicate() throws Exception {
        saveExisting("T95-Mixed", madeUpPassword());
        saveExisting("t95-MIXED", madeUpPassword());
        saveExisting("t95-lower", madeUpPassword());

        for (String loginId : List.of("t95-mixed", "T95-Mixed", "T95-MIXED", "t95-lower", "T95-LOWER")) {
            checkExists(loginId).andExpect(status().isOk()).andExpect(jsonPath("$.data").value(true));
            register(loginId, madeUpPassword()).andExpect(status().isConflict()).andExpect(jsonPath("$.code").value("AUTH010"));
        }
        assertThat(userRepository.count()).isEqualTo(3);
    }

    @Test
    @DisplayName("규칙에 어긋난 기존 아이디도 그대로 로그인된다")
    void existingLoginIdsStillWork() throws Exception {
        for (String loginId : List.of("t9", "지어낸 아이디", "T95-Old", "t95@old", " t95old ", "o".repeat(50))) {
            String password = madeUpPassword();
            User user = saveExisting(loginId, password);

            login(loginId, password).andExpect(status().isOk()).andExpect(jsonPath("$.data.user.id").value(user.getId()));
        }
    }

    @Test
    @DisplayName("대소문자만 다른 기존 계정이 있으면 적은 그대로의 계정으로 로그인한다")
    void exactLoginIdComesFirst() throws Exception {
        String upperPassword = madeUpPassword();
        String lowerPassword = madeUpPassword();
        User upper = saveExisting("T95-Pair", upperPassword);
        User lower = saveExisting("t95-pair", lowerPassword);

        login("T95-Pair", upperPassword).andExpect(status().isOk()).andExpect(jsonPath("$.data.user.id").value(upper.getId()));
        login("t95-pair", lowerPassword).andExpect(status().isOk()).andExpect(jsonPath("$.data.user.id").value(lower.getId()));
        login("T95-Pair", lowerPassword).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("AUTH001"));
    }

    @Test
    @DisplayName("로그인 실패의 응답과 비밀번호 견주기는 아이디를 어떻게 적어도 같다")
    void failedLoginIsTheSame() throws Exception {
        saveExisting("t95-known", madeUpPassword());

        for (String loginId : List.of("t95-known", "T95-KNOWN", "t95-unknown", "T95-UNKNOWN", "지어낸아이디")) {
            clearInvocations(passwordEncoder);
            login(loginId, madeUpPassword()).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("AUTH001"));
            verify(passwordEncoder, times(1)).matches(anyString(), anyString());
        }
    }
}
