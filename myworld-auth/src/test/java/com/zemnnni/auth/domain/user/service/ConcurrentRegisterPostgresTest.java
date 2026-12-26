package com.zemnnni.auth.domain.user.service;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.user.controller.UserController;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.repository.UserRoleRepository;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.GlobalExceptionHandler;
import com.zemnnni.common.util.UlidUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import org.junit.jupiter.api.extension.ExtendWith;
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
import org.springframework.http.MediaType;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.setup.MockMvcBuilders;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

/**
 * @작성자 : zemnnni
 * @파일명 : ConcurrentRegisterPostgresTest
 * @작성일 : 2026-12-26
 * @설명 : 같은 새 아이디를 동시에 가입하는 경우(T-114). 실제 PostgreSQL에 시험용 DB를 따로 만들어 Flyway로 표를 세우고 끝나면 지운다.
 *        AUTH_IT_ADMIN_URL(127.0.0.1의 JDBC 주소)이 있을 때만 돌고, ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@EnabledIfEnvironmentVariable(named = "AUTH_IT_ADMIN_URL", matches = ".+")
@ExtendWith(OutputCaptureExtension.class)
@DataJpaTest(properties = {
        "spring.jpa.properties.hibernate.show_sql=false",
        /* 동시 요청이 저마다 커넥션을 쥔 채 서로를 기다리므로 요청 수보다 커야 한다 */
        "spring.datasource.hikari.maximum-pool-size=22"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, UserService.class, UserRoleResolver.class, ConcurrentRegisterPostgresTest.TestBeans.class})
class ConcurrentRegisterPostgresTest {

    private static final int REQUESTS = 20;
    private static final String LOCAL_URL = "jdbc:postgresql://127\\.0\\.0\\.1:\\d{1,5}/[a-z0-9_]+";
    private static final String DATABASE = "myworld_auth_it_" + UlidUtils.generate().toLowerCase();

    @TestConfiguration
    static class TestBeans {
        /* 비밀번호를 바꾸는 자리는 아이디가 있는지 본 뒤, 저장하기 전이다. 여기서 모두 모일 때까지 기다려
           모든 요청이 "없는 아이디"를 본 상태로 저장하게 한다 */
        @Bean
        PasswordEncoder passwordEncoder() {
            CyclicBarrier allChecked = new CyclicBarrier(REQUESTS);
            return new PasswordEncoder() {
                @Override
                public String encode(final CharSequence rawPassword) {
                    try {
                        allChecked.await(30, TimeUnit.SECONDS);
                    } catch (Exception e) {
                        throw new IllegalStateException("동시 요청이 모이지 않았다", e);
                    }
                    return "made-up-hash";
                }

                @Override
                public boolean matches(final CharSequence rawPassword, final String encodedPassword) {
                    return false;
                }
            };
        }
    }

    @DynamicPropertySource
    static void database(final DynamicPropertyRegistry registry) throws SQLException {
        String adminUrl = adminUrl();
        execute("CREATE DATABASE " + DATABASE);
        String url = adminUrl.substring(0, adminUrl.lastIndexOf('/') + 1) + DATABASE;
        registry.add("spring.datasource.url", () -> url);
        registry.add("spring.datasource.username", () -> "postgres");
        registry.add("spring.datasource.password", () -> "");
    }

    @AfterAll
    static void dropDatabase() throws SQLException {
        execute("DROP DATABASE IF EXISTS " + DATABASE + " WITH (FORCE)");
    }

    /* 실수로 다른 DB에 붙지 않게 이 PC의 주소만 받는다. 주소는 오류 문구에 싣지 않는다 */
    private static String adminUrl() {
        String url = System.getenv("AUTH_IT_ADMIN_URL");
        if (url == null || !url.matches(LOCAL_URL)) {
            throw new IllegalStateException("AUTH_IT_ADMIN_URL은 jdbc:postgresql://127.0.0.1:<port>/<database> 꼴만 받는다");
        }
        return url;
    }

    private static void execute(final String sql) throws SQLException {
        try (Connection connection = DriverManager.getConnection(adminUrl(), "postgres", "");
             Statement statement = connection.createStatement()) {
            statement.execute(sql);
        }
    }

    @Autowired private UserService userService;
    @Autowired private UserRepository userRepository;
    @Autowired private UserRoleRepository userRoleRepository;
    @Autowired private UserPreferenceRepository userPreferenceRepository;

    @MockBean private UserWithdrawalService userWithdrawalService;

    private final ObjectMapper objectMapper = new ObjectMapper();

    @Test
    @DisplayName("같은 아이디를 동시에 20번 가입하면 하나만 성공하고 나머지는 409 AUTH010이며 줄은 하나씩만 남는다")
    void sameLoginIdAtOnce(final CapturedOutput output) throws Exception {
        MockMvc mockMvc = MockMvcBuilders.standaloneSetup(new UserController(userService, userWithdrawalService))
                .setControllerAdvice(new GlobalExceptionHandler())
                .build();
        String body = objectMapper.writeValueAsString(
                Map.of("loginId", "t114-same", "password", "pw-" + UlidUtils.generate(), "nickname", "t114"));

        ExecutorService pool = Executors.newFixedThreadPool(REQUESTS);
        List<String> results = new ArrayList<>();
        try {
            List<Future<String>> futures = new ArrayList<>();
            for (int i = 0; i < REQUESTS; i++) {
                futures.add(pool.submit(() -> {
                    MockHttpServletResponse response = mockMvc
                            .perform(post("/api/v1/users").contentType(MediaType.APPLICATION_JSON).content(body))
                            .andReturn().getResponse();
                    JsonNode code = objectMapper.readTree(response.getContentAsString()).path("code");
                    return response.getStatus() == 200 ? "200" : response.getStatus() + " " + code.asText();
                }));
            }
            for (Future<String> future : futures) {
                results.add(future.get(60, TimeUnit.SECONDS));
            }
        } finally {
            pool.shutdownNow();
        }

        List<String> expected = new ArrayList<>(Collections.nCopies(REQUESTS - 1, "409 AUTH010"));
        expected.add("200");
        assertThat(results).containsExactlyInAnyOrderElementsOf(expected);
        assertThat(userRepository.count()).isEqualTo(1);
        assertThat(userRoleRepository.count()).isEqualTo(1);
        assertThat(userPreferenceRepository.count()).isEqualTo(1);
        /* 드라이버의 원문 메시지에는 겹친 값이 들어 있다 */
        assertThat(output.getAll()).doesNotContain("Key (login_id)");
    }
}
