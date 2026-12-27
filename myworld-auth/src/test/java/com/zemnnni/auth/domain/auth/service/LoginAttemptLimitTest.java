package com.zemnnni.auth.domain.auth.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ObjectNode;
import com.zemnnni.auth.domain.auth.controller.AuthController;
import com.zemnnni.auth.domain.auth.support.AuthCookieWriter;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.setting.service.SystemSettingService;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.GlobalExceptionHandler;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import jakarta.servlet.http.Cookie;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mockito;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.MediaType;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.ZoneId;
import java.time.ZoneOffset;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.clearInvocations;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

/**
 * @작성자 : zemnnni
 * @파일명 : LoginAttemptLimitTest
 * @작성일 : 2026-12-27
 * @설명 : 한 아이디로 로그인을 잇달아 틀렸을 때의 응답(T-113)과, 기본 설정에서 로그인이 SQL을 로그에 남기지 않는지.
 *        메모리 DB(H2)에 실제 저장소와 AuthService를 올리고 컨트롤러와 공통 예외 핸들러를 거친 응답을 본다. 값은 모두 지어낸 것이다.
 */
@DataJpaTest(showSql = false, properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.datasource.url=jdbc:h2:mem:t113login;DB_CLOSE_DELAY=-1",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, RefreshTokenService.class, AuthService.class, LogoutTimeRecorder.class, UserRoleResolver.class,
        UserRowLock.class, LoginAttemptLimitTest.TestBeans.class})
@ExtendWith(OutputCaptureExtension.class)
class LoginAttemptLimitTest {

    private static final int LIMIT = LoginAttemptLimiter.MAX_FAILURES;

    private static final ShiftedClock LIMITER_CLOCK = new ShiftedClock();

    /* 실제 시각에 더한 만큼 앞선 시계 */
    static class ShiftedClock extends Clock {
        private volatile Duration shift = Duration.ZERO;

        void advance(final Duration duration) {
            shift = shift.plus(duration);
        }

        @Override
        public Instant instant() {
            return Instant.now().plus(shift);
        }

        @Override
        public ZoneId getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(final ZoneId zone) {
            return this;
        }
    }

    @TestConfiguration
    static class TestBeans {
        @Bean
        Clock clock() {
            return Clock.systemUTC();
        }

        @Bean
        LoginAttemptLimiter loginAttemptLimiter() {
            return new LoginAttemptLimiter(LIMITER_CLOCK, 1000);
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

    /* 세는 곳은 시험끼리 나눠 쓰므로 시험마다 다른 아이디를 쓴다 */
    private String loginId;
    private String password;
    private User user;

    @BeforeEach
    void setUp() {
        given(settingService.getInt(anyString(), anyInt())).willReturn(30);
        mockMvc = MockMvcBuilders
                .standaloneSetup(new AuthController(authService, new AuthCookieWriter(refreshTokenService)))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        loginId = "t113-" + UlidUtils.generate().toLowerCase(Locale.ROOT);
        password = madeUpPassword();
        user = userRepository.save(User.builder().id(UlidUtils.generate()).loginId(loginId)
                .password(passwordEncoder.encode(password)).nickname("t113").status("ACTIVE").useYn(YnUtils.Y).build());
        clearInvocations(passwordEncoder);
    }

    private static String madeUpPassword() {
        return "pw-" + UlidUtils.generate();
    }

    private MockHttpServletResponse login(final String id, final String pw) throws Exception {
        return mockMvc.perform(post("/api/v1/auth/login").contentType(MediaType.APPLICATION_JSON)
                .content(objectMapper.writeValueAsString(Map.of("loginId", id, "password", pw)))).andReturn().getResponse();
    }

    private String code(final MockHttpServletResponse response) throws Exception {
        return objectMapper.readTree(response.getContentAsByteArray()).path("code").asText();
    }

    private void failLogin(final String id, final int count) throws Exception {
        for (int i = 0; i < count; i++) {
            MockHttpServletResponse response = login(id, madeUpPassword());
            assertThat(response.getStatus()).isEqualTo(401);
            assertThat(code(response)).isEqualTo("AUTH001");
        }
    }

    private void assertLimited(final MockHttpServletResponse response) throws Exception {
        assertThat(response.getStatus()).isEqualTo(429);
        assertThat(code(response)).isEqualTo("AUTH050");
        assertThat(Long.parseLong(response.getHeader("Retry-After"))).isBetween(1L, LoginAttemptLimiter.WINDOW.toSeconds());
    }

    @Test
    @DisplayName("19번 틀리고 맞으면 로그인되고 다시 0부터 센다")
    void logsInAfterNineteenFailures() throws Exception {
        failLogin(loginId, LIMIT - 1);
        assertThat(login(loginId, password).getStatus()).isEqualTo(200);
        failLogin(loginId, LIMIT - 1);
        assertThat(login(loginId, password).getStatus()).isEqualTo(200);
    }

    @Test
    @DisplayName("20번 틀리면 맞는 비밀번호도 견주지 않고 429이고, 15분 뒤 풀린다")
    void rejectsCorrectPasswordUntilWindowPasses() throws Exception {
        failLogin(loginId, LIMIT);
        clearInvocations(passwordEncoder);

        assertLimited(login(loginId, password));
        assertLimited(login(loginId.toUpperCase(Locale.ROOT), password));
        assertLimited(login(" " + loginId + " ", password));
        verify(passwordEncoder, never()).matches(any(), anyString());
        assertThat(userRepository.findById(user.getId()).orElseThrow().getUseYn()).isEqualTo(YnUtils.Y);

        LIMITER_CLOCK.advance(LoginAttemptLimiter.WINDOW);
        assertThat(login(loginId, password).getStatus()).isEqualTo(200);
    }

    @Test
    @DisplayName("대소문자를 바꿔 가며 틀려도 같은 수로 센다")
    void countsCaseVariantsTogether() throws Exception {
        failLogin(loginId, LIMIT / 2);
        failLogin(loginId.toUpperCase(Locale.ROOT), LIMIT / 2);
        assertLimited(login(loginId, password));
    }

    @Test
    @DisplayName("없는 아이디도 있는 아이디와 같은 차례, 상태, 본문으로 답하고 견주는 횟수도 같다")
    void unknownLoginIdAnswersTheSame() throws Exception {
        String unknown = "t113-" + UlidUtils.generate().toLowerCase(Locale.ROOT);
        List<String> known = answers(loginId);
        assertThat(answers(unknown)).isEqualTo(known);
        assertThat(known).hasSize(LIMIT + 4);
    }

    /* 틀린 로그인과 표기를 바꾼 로그인의 상태와 본문(요청마다 다른 추적 ID는 뺀다). 견준 횟수를 함께 확인한다 */
    private List<String> answers(final String id) throws Exception {
        clearInvocations(passwordEncoder);
        List<String> answers = new ArrayList<>();
        for (int i = 0; i < LIMIT + 1; i++) {
            answers.add(answer(id));
        }
        answers.add(answer(id.toUpperCase(Locale.ROOT)));
        answers.add(answer(" " + id));
        answers.add(answer(id + " "));
        verify(passwordEncoder, times(LIMIT)).matches(any(), anyString());
        return answers;
    }

    private String answer(final String id) throws Exception {
        MockHttpServletResponse response = login(id, madeUpPassword());
        ObjectNode body = (ObjectNode) objectMapper.readTree(response.getContentAsByteArray());
        body.remove("traceId");
        return response.getStatus() + " " + body + " " + (response.getHeader("Retry-After") != null);
    }

    @Test
    @DisplayName("동시에 100번 보내도 20번까지만 견준다")
    void concurrentRequestsCompareAtMostTwenty() throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(100);
        try {
            CountDownLatch start = new CountDownLatch(1);
            List<Future<Integer>> results = new ArrayList<>();
            for (int i = 0; i < 100; i++) {
                results.add(pool.submit(() -> {
                    start.await();
                    return login(loginId, madeUpPassword()).getStatus();
                }));
            }
            start.countDown();
            int compared = 0;
            for (Future<Integer> result : results) {
                int status = result.get(60, TimeUnit.SECONDS);
                assertThat(status).isIn(401, 429);
                compared += status == 401 ? 1 : 0;
            }
            assertThat(compared).isEqualTo(LIMIT);
        } finally {
            pool.shutdownNow();
        }
        verify(passwordEncoder, times(LIMIT)).matches(any(), anyString());
        assertLimited(login(loginId, password));
    }

    @Test
    @DisplayName("로그인을 받지 않는 동안에도 이미 로그인한 세션의 갱신은 된다")
    void refreshStillWorksWhileLimited() throws Exception {
        Cookie session = login(loginId, password).getCookie(AuthCookieWriter.REFRESH_COOKIE_NAME);
        failLogin(loginId, LIMIT);
        assertLimited(login(loginId, password));

        MockHttpServletResponse refreshed = mockMvc.perform(post("/api/v1/auth/silent").cookie(session)).andReturn().getResponse();
        assertThat(refreshed.getStatus()).isEqualTo(200);
        assertLimited(login(loginId, password));
    }

    @Test
    @DisplayName("값이 빈 요청처럼 견주지 않고 거절하는 요청은 세지 않는다")
    void requestsWithoutComparisonAreNotCounted() throws Exception {
        for (int i = 0; i < LIMIT + 1; i++) {
            assertThat(login(loginId, "").getStatus()).isEqualTo(401);
        }
        assertThat(login(loginId, password).getStatus()).isEqualTo(200);
    }

    @Test
    @DisplayName("기본 설정에서 로그인은 SQL을 로그에 남기지 않고 앱의 로그 줄은 남긴다")
    void loginDoesNotLogSql(final CapturedOutput output) throws Exception {
        assertThat(login(loginId, password).getStatus()).isEqualTo(200);

        assertThat(output.getAll()).contains("[AuthService] 사용자 인증 성공")
                .doesNotContain("Hibernate:").doesNotContainIgnoringCase("select ").doesNotContainIgnoringCase("insert into");
    }
}
