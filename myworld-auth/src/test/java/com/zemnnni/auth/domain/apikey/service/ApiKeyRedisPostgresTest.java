package com.zemnnni.auth.domain.apikey.service;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateRequest;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateResponse;
import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import com.zemnnni.auth.domain.apikey.support.ApiKeyCreateLimiter;
import com.zemnnni.auth.domain.apikey.support.ApiKeyGenerator;
import com.zemnnni.auth.domain.apikey.support.ApiKeyLimitException;
import com.zemnnni.auth.domain.apikey.support.ApiKeyPasswordLimiter;
import com.zemnnni.auth.domain.apikey.support.ApiKeyRedisStore;
import com.zemnnni.auth.domain.apikey.support.NotificationEventPublisher;
import com.zemnnni.auth.domain.auth.support.LoginAttemptLimiter;
import com.zemnnni.auth.domain.auth.support.LogoutTimeRecorder;
import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.domain.user.service.LastAdminGuard;
import com.zemnnni.auth.domain.user.service.UserRoleResolver;
import com.zemnnni.auth.domain.user.service.UserService;
import com.zemnnni.auth.domain.user.service.UserWithdrawalService;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.support.PostgresTestDatabase;
import com.zemnnni.auth.support.StallingRelay;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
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
import org.springframework.dao.ConcurrencyFailureException;
import org.springframework.dao.QueryTimeoutException;
import org.springframework.data.redis.connection.RedisStandaloneConfiguration;
import org.springframework.data.redis.connection.lettuce.LettuceConnectionFactory;
import org.springframework.data.domain.Range;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.http.HttpHeaders;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

import java.net.ServerSocket;
import java.sql.SQLException;
import java.time.Clock;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import java.util.regex.Pattern;
import java.util.stream.IntStream;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.assertj.core.api.Assertions.catchThrowable;
import static org.mockito.BDDMockito.given;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyRedisPostgresTest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키의 횟수 제한, 늦게 닿는 쓰기(T-159e), 만들 때의 비밀번호 확인과 알림(T-159g)을 진짜 Redis와 PostgreSQL에서 본다.
 *        다른 auth는 중계기(StallingRelay)를 거쳐 Redis에 붙는 두 번째 ApiKeyService로 만든다.
 *        Redis는 127.0.0.1의 MYWORLD_REDIS_PORT(없으면 56379)이고 떠 있는 스택과 섞이지 않게 12번 DB를 쓴다.
 *        ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
@DataJpaTest(properties = {
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.jpa.hibernate.ddl-auto=validate",
        "spring.datasource.hikari.maximum-pool-size=20"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ExtendWith(OutputCaptureExtension.class)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, ApiKeyService.class, ApiKeySyncScheduler.class, ApiKeyRedisStore.class, ApiKeyCreateLimiter.class,
        ApiKeyPasswordLimiter.class, ApiKeyCreatedNotifier.class, NotificationEventPublisher.class,
        UserRowLock.class, UserService.class, UserWithdrawalService.class, UserRoleResolver.class, LastAdminGuard.class,
        LogoutTimeRecorder.class, LoginAttemptLimiter.class, ApiKeyRedisPostgresTest.TestBeans.class})
class ApiKeyRedisPostgresTest {

    private static final PostgresTestDatabase DATABASE = new PostgresTestDatabase();
    private static final int REDIS_PORT = Integer.parseInt(System.getenv().getOrDefault("MYWORLD_REDIS_PORT", "56379"));
    private static final int REDIS_DB = 12;
    private static final Pattern MIRROR_KEY = Pattern.compile("auth:apikey:[0-9a-f]{64}");
    private static final int LATE_ROUNDS = 4;
    private static final String ADMIN_ID = "made-up-admin";
    private static final String STREAM = "myworld:events:notification";
    private static final String PASSWORD = "made-up-password";
    private static final String WRONG_PASSWORD = "made-up-no";
    private static final String STORED_PASSWORD = "made-up-stored";

    @TestConfiguration
    static class TestBeans {
        @Bean
        Clock clock() {
            return Clock.systemDefaultZone();
        }

        @Bean
        ObjectMapper objectMapper() {
            return new ObjectMapper();
        }

        @Bean
        LettuceConnectionFactory redisConnectionFactory() {
            return connectionFactory(REDIS_PORT);
        }

        @Bean
        StringRedisTemplate stringRedisTemplate(final LettuceConnectionFactory factory) {
            return new StringRedisTemplate(factory);
        }
    }

    @Autowired ApiKeyService apiKeyService;
    @Autowired ApiKeySyncScheduler scheduler;
    @Autowired ApiKeyRedisStore apiKeyRedisStore;
    @Autowired ApiKeyRepository apiKeyRepository;
    @Autowired UserRepository userRepository;
    @Autowired UserService userService;
    @Autowired UserWithdrawalService userWithdrawalService;
    @Autowired UserRowLock userRowLock;
    @Autowired PlatformTransactionManager transactionManager;
    @Autowired StringRedisTemplate redis;
    @Autowired ObjectMapper objectMapper;
    @Autowired Clock clock;
    @MockBean PasswordEncoder passwordEncoder;

    @DynamicPropertySource
    static void database(final DynamicPropertyRegistry registry) throws SQLException {
        DATABASE.create(registry);
    }

    @AfterAll
    static void dropDatabase() throws SQLException {
        DATABASE.drop();
    }

    @BeforeEach
    void setUp() {
        apiKeyRepository.deleteAllInBatch();
        userRepository.deleteAllInBatch();
        redis.delete(STREAM);
        given(passwordEncoder.matches(PASSWORD, STORED_PASSWORD)).willReturn(true);
    }

    private static LettuceConnectionFactory connectionFactory(final int port) {
        final RedisStandaloneConfiguration configuration = new RedisStandaloneConfiguration("127.0.0.1", port);
        configuration.setDatabase(REDIS_DB);
        return new LettuceConnectionFactory(configuration);
    }

    /* 다른 auth. 같은 DB를 쓰고 Redis에는 받은 포트로 붙는다 */
    private final class OtherAuth implements AutoCloseable {
        private final LettuceConnectionFactory factory;
        private final StringRedisTemplate template;
        private final ApiKeyService service;

        private OtherAuth(final int redisPort) {
            factory = connectionFactory(redisPort);
            factory.afterPropertiesSet();
            factory.start();
            template = new StringRedisTemplate(factory);
            service = new ApiKeyService(apiKeyRepository, new ApiKeyRedisStore(template, objectMapper), new ApiKeyCreateLimiter(template),
                    new ApiKeyPasswordLimiter(template),
                    new ApiKeyCreatedNotifier(apiKeyRepository, new NotificationEventPublisher(template), clock),
                    userRepository, passwordEncoder, userRowLock, transactionManager, clock);
        }

        private void inTransaction(final Consumer<ApiKeyService> work) {
            new TransactionTemplate(transactionManager).executeWithoutResult(status -> work.accept(service));
        }

        @Override
        public void close() {
            factory.destroy();
        }
    }

    private String newUser() {
        return userRepository.save(User.builder().id(UlidUtils.generate()).nickname("t159e").password(STORED_PASSWORD)
                .status("ACTIVE").useYn(YnUtils.Y).build()).getId();
    }

    private static ApiKeyCreateRequest request() {
        return request(PASSWORD);
    }

    private static ApiKeyCreateRequest request(final String password) {
        return new ApiKeyCreateRequest("내 PC", List.of("notify:send"), password);
    }

    private ApiKeyCreateResponse create(final String userId) {
        return apiKeyService.create(userId, request());
    }

    private static String mirrorKey(final ApiKeyCreateResponse created) {
        return "auth:apikey:" + ApiKeyGenerator.hash(created.getKey());
    }

    private boolean mirrored(final ApiKeyCreateResponse created) {
        return Boolean.TRUE.equals(redis.hasKey(mirrorKey(created)));
    }

    /* 게이트웨이가 이 사용자로 받아들일 값의 수 */
    private long mirroredCount(final String userId) {
        return redis.keys("auth:apikey:*").stream().filter(key -> MIRROR_KEY.matcher(key).matches())
                .map(key -> redis.opsForValue().get(key)).filter(value -> value != null && value.contains(userId)).count();
    }

    private static AuthErrorCode codeOf(final Runnable work) {
        final Throwable thrown = catchThrowable(work::run);
        assertThat(thrown).isInstanceOf(ZemnnniException.class);
        return (AuthErrorCode) ((ZemnnniException) thrown).getErrorCode();
    }

    @Test
    @DisplayName("한 시간에 10번까지 만들 수 있고, 11번째는 429와 Retry-After, 한 시간이 지나면 다시 만들 수 있다")
    void createsAreLimitedPerHour() {
        String userId = newUser();
        for (int i = 0; i < 10; i++) {
            apiKeyService.revoke(userId, create(userId).getId());
        }

        Throwable eleventh = catchThrowable(() -> create(userId));
        assertThat(eleventh).isInstanceOf(ApiKeyLimitException.class);
        assertThat(((ApiKeyLimitException) eleventh).getErrorCode()).isEqualTo(AuthErrorCode.API_KEY_CREATE_TOO_MANY);
        String retryAfter = ((ApiKeyLimitException) eleventh).getHeaders().getFirst(HttpHeaders.RETRY_AFTER);
        assertThat(Long.parseLong(retryAfter)).isBetween(3_500L, 3_600L);
        assertThat(apiKeyRepository.count()).isEqualTo(10);
        assertThat(create(newUser()).getId()).as("다른 사용자는 그대로").isNotNull();

        /* 만든 시각을 한 시간 앞으로 옮긴다 */
        String createsKey = "auth:apikey:creates:" + userId;
        assertThat(redis.getExpire(createsKey)).isBetween(3_500L, 3_600L);
        redis.opsForZSet().range(createsKey, 0, 0).forEach(oldest -> redis.opsForZSet().incrementScore(createsKey, oldest, -3_600_000));
        assertThat(create(userId).getId()).as("하나가 지나면 하나").isNotNull();
        assertThat(codeOf(() -> create(userId))).isEqualTo(AuthErrorCode.API_KEY_CREATE_TOO_MANY);
    }

    @Test
    @DisplayName("Redis가 죽어 있으면 만들기는 503이고 아무것도 남지 않는다")
    void createNeedsRedis() throws Exception {
        String userId = newUser();
        int closedPort;
        try (ServerSocket socket = new ServerSocket(0)) {
            closedPort = socket.getLocalPort();
        }
        try (OtherAuth other = new OtherAuth(closedPort)) {
            assertThat(codeOf(() -> other.service.create(userId, request())))
                    .isEqualTo(AuthErrorCode.API_KEY_CREATE_UNAVAILABLE);
        }
        assertThat(apiKeyRepository.count()).isZero();
    }

    private List<Map<Object, Object>> events() {
        return redis.opsForStream().range(STREAM, Range.unbounded()).stream().map(message -> message.getValue()).toList();
    }

    @Test
    @DisplayName("만들면 알림 스트림에 계약대로 하나가 들어가고, 다음 주기에는 더 가지 않는다")
    void createPublishesContractEvent() {
        String userId = newUser();
        ApiKeyCreateResponse created = create(userId);
        scheduler.syncLiveKeys();

        List<Map<Object, Object>> events = events();
        assertThat(events).hasSize(1);
        assertThat(events.get(0)).hasSize(11).containsEntry("version", "1").containsEntry("userId", userId)
                .containsEntry("service", "system").containsEntry("type", "apikey.created").containsEntry("level", "important")
                .containsEntry("title", "새 API 키가 만들어졌어요").containsEntry("path", "")
                .containsEntry("body", "이름: 내 PC\n내가 만든 것이 아니면 홈의 개발자 센터에서 바로 끊고 비밀번호를 바꾸세요.")
                .containsEntry("dedupeKey", "apikey.created:" + created.getId());
        assertThat(String.valueOf(events.get(0).get("eventId"))).matches("[0-9a-z]{26}");
        assertThat(String.valueOf(events.get(0).get("occurredAt"))).matches("\\d{4}-\\d\\d-\\d\\dT\\d\\d:\\d\\d:\\d\\dZ");
        assertThat(events.toString().contains(created.getKey())).as("원문 없음").isFalse();
        assertThat(events.toString().contains(created.getKeyPrefix())).as("앞 8자 없음").isFalse();
        assertThat(events.toString().contains(ApiKeyGenerator.hash(created.getKey()))).as("해시 없음").isFalse();
        assertThat(events.toString().contains(PASSWORD)).as("비밀번호 없음").isFalse();
    }

    @Test
    @DisplayName("스트림에 쓰지 못해도 키는 만들어지고, 쓸 수 있게 되면 다음 주기에 알림 하나가 간다")
    void failedNotificationGoesOutNextRound() {
        String userId = newUser();
        /* 스트림이 아닌 값이 있으면 XADD만 실패한다 */
        redis.opsForValue().set(STREAM, "made-up");
        ApiKeyCreateResponse created = create(userId);
        assertThat(mirrored(created)).isTrue();
        scheduler.syncLiveKeys();
        assertThat(apiKeyRepository.findById(created.getId()).orElseThrow().getNotifiedDt()).isNull();

        redis.delete(STREAM);
        scheduler.syncLiveKeys();
        scheduler.syncLiveKeys();
        assertThat(events()).extracting(event -> event.get("dedupeKey")).containsExactly("apikey.created:" + created.getId());
    }

    @Test
    @DisplayName("비밀번호를 다섯 번 틀리면 429와 Retry-After, 15분이 지나면 다시 견준다. 맞히면 횟수가 지워진다")
    void wrongPasswordsAreLimited() {
        String userId = newUser();
        String failuresKey = "auth:apikey:password-failures:" + userId;
        for (int i = 0; i < 4; i++) {
            assertThat(codeOf(() -> apiKeyService.create(userId, request(WRONG_PASSWORD)))).isEqualTo(AuthErrorCode.API_KEY_PASSWORD_MISMATCH);
        }
        assertThat(redis.getExpire(failuresKey)).isBetween(800L, 900L);
        create(userId);
        assertThat(redis.hasKey(failuresKey)).isFalse();

        for (int i = 0; i < 5; i++) {
            assertThat(codeOf(() -> apiKeyService.create(userId, request(WRONG_PASSWORD)))).isEqualTo(AuthErrorCode.API_KEY_PASSWORD_MISMATCH);
        }
        Throwable sixth = catchThrowable(() -> create(userId));
        assertThat(sixth).isInstanceOf(ApiKeyLimitException.class);
        assertThat(((ApiKeyLimitException) sixth).getErrorCode()).isEqualTo(AuthErrorCode.API_KEY_PASSWORD_TOO_MANY);
        assertThat(Long.parseLong(((ApiKeyLimitException) sixth).getHeaders().getFirst(HttpHeaders.RETRY_AFTER))).isBetween(800L, 900L);
        assertThat(apiKeyRepository.count()).isEqualTo(1);
        assertThat(events()).hasSize(1);

        /* 틀린 시각 하나를 15분 앞으로 옮긴다 */
        redis.opsForZSet().range(failuresKey, 0, 0).forEach(oldest -> redis.opsForZSet().incrementScore(failuresKey, oldest, -900_000));
        assertThat(create(userId).getId()).isNotNull();
    }

    @Test
    @DisplayName("틀린 비밀번호를 한꺼번에 보내도 다섯 번까지만 견준다")
    void overlappingWrongPasswordsStayWithinLimit() {
        String userId = newUser();
        List<CompletableFuture<AuthErrorCode>> tries = IntStream.range(0, 20)
                .mapToObj(i -> CompletableFuture.supplyAsync(() -> codeOf(() -> apiKeyService.create(userId, request(WRONG_PASSWORD)))))
                .toList();

        assertThat(tries.stream().map(CompletableFuture::join).filter(AuthErrorCode.API_KEY_PASSWORD_MISMATCH::equals)).hasSize(5);
    }

    /* 다른 auth의 쓰기를 붙들고, 그 auth가 포기한 뒤 action을 하고, 붙든 쓰기를 Redis에 보낸다 */
    private void lateWrite(final Consumer<OtherAuth> write, final Class<? extends Throwable> givesUpWith, final Runnable action) throws Exception {
        try (StallingRelay relay = new StallingRelay(REDIS_PORT, MIRROR_KEY); OtherAuth other = new OtherAuth(relay.port())) {
            CompletableFuture<Throwable> writing = CompletableFuture.supplyAsync(() -> catchThrowable(() -> write.accept(other)));
            relay.awaitStalled();
            assertThat(writing.get(20, TimeUnit.SECONDS)).isInstanceOf(givesUpWith);
            action.run();
            relay.release();
        }
    }

    /* 라운드를 한꺼번에 돌린다. 하나하나가 포기까지 2초를 기다린다 */
    private static void inParallel(final int rounds, final Round round) {
        final List<CompletableFuture<Void>> running = new ArrayList<>();
        IntStream.range(0, rounds).forEach(i -> running.add(CompletableFuture.runAsync(() -> {
            try {
                round.run();
            } catch (Exception e) {
                throw new IllegalStateException(e);
            }
        }, work -> new Thread(work, "late-round").start())));
        running.forEach(CompletableFuture::join);
    }

    private interface Round {
        void run() throws Exception;
    }

    @Test
    @DisplayName("끊기, 정지, 탈퇴 뒤에 다른 auth의 다시 쓰기가 Redis에 닿아도 키는 돌아오지 않는다")
    void lateSyncDoesNotBringKeysBack() {
        inParallel(LATE_ROUNDS, () -> {
            String userId = newUser();
            ApiKeyCreateResponse revoked = create(userId);
            lateWrite(other -> other.inTransaction(service -> service.syncUser(userId)), QueryTimeoutException.class,
                    () -> apiKeyService.revoke(userId, revoked.getId()));
            assertThat(mirrored(revoked)).as("끊은 키").isFalse();
        });
        inParallel(LATE_ROUNDS, () -> {
            String userId = newUser();
            ApiKeyCreateResponse created = create(userId);
            lateWrite(other -> other.inTransaction(service -> service.syncUser(userId)), QueryTimeoutException.class,
                    () -> userService.toggleStatus(userId, ADMIN_ID));
            assertThat(mirrored(created)).as("정지한 계정의 키").isFalse();

            userService.toggleStatus(userId, ADMIN_ID);
            apiKeyService.syncUser(userId);
            assertThat(mirrored(created)).as("다시 살리면 다음 주기에 돌아옴").isTrue();
        });
        inParallel(LATE_ROUNDS, () -> {
            String userId = newUser();
            ApiKeyCreateResponse created = create(userId);
            lateWrite(other -> other.inTransaction(service -> service.syncUser(userId)), QueryTimeoutException.class,
                    () -> userWithdrawalService.withdraw(userId));
            assertThat(mirrored(created)).as("탈퇴한 계정의 키").isFalse();
        });
    }

    @Test
    @DisplayName("정지 뒤에 다른 auth의 만들기 쓰기가 Redis에 닿아도 그 계정의 키는 없다")
    void lateCreateDoesNotLeaveKey() {
        inParallel(LATE_ROUNDS, () -> {
            String userId = newUser();
            create(userId);
            lateWrite(other -> other.service.create(userId, request()), ZemnnniException.class,
                    () -> userService.toggleStatus(userId, ADMIN_ID));
            assertThat(mirroredCount(userId)).isZero();
        });
    }

    @Test
    @DisplayName("중계기는 붙들어 둔 요청을 놓아주면 Redis에 전한다")
    void relayReallyDeliversLate() throws Exception {
        String userId = newUser();
        ApiKeyCreateResponse created = create(userId);
        try (StallingRelay relay = new StallingRelay(REDIS_PORT, MIRROR_KEY); OtherAuth other = new OtherAuth(relay.port())) {
            CompletableFuture<Void> writing = CompletableFuture.runAsync(() -> other.template.opsForValue().set(mirrorKey(created), "made-up"));
            relay.awaitStalled();
            apiKeyService.revoke(userId, created.getId());
            assertThat(mirrored(created)).isFalse();
            relay.release();
            writing.get(20, TimeUnit.SECONDS);
        }
        assertThat(mirrored(created)).isTrue();
        redis.delete(mirrorKey(created));
    }

    @Test
    @DisplayName("끊기 전에 받은 쓰기표로는 만들기든 다시 쓰기든 끊은 키를 쓸 수 없다 (50번)")
    void oldTicketsAreRefused() {
        for (int i = 0; i < 25; i++) {
            String userId = newUser();
            String createTicket = apiKeyRedisStore.openWrite(userId);
            ApiKeyCreateResponse created = create(userId);
            List<ApiKey> keys = List.of(apiKeyRepository.findById(created.getId()).orElseThrow());
            String syncTicket = apiKeyRedisStore.openWrite(userId);

            apiKeyService.revoke(userId, created.getId());

            for (String ticket : List.of(createTicket, syncTicket)) {
                assertThatThrownBy(() -> apiKeyRedisStore.put(userId, ticket, keys)).isInstanceOf(ConcurrencyFailureException.class);
                assertThat(mirrored(created)).isFalse();
            }
        }
    }

    @Test
    @DisplayName("표시가 사라진 뒤에 닿은 오래된 쓰기도 받지 않는다. 표시는 미러보다 오래 남는다")
    void staleTicketsAreRefused() {
        String userId = newUser();
        ApiKeyCreateResponse created = create(userId);
        List<ApiKey> keys = List.of(apiKeyRepository.findById(created.getId()).orElseThrow());
        assertThat(redis.getExpire(mirrorKey(created))).isBetween(890L, 900L);
        String ticket = apiKeyRedisStore.openWrite(userId);
        apiKeyService.revoke(userId, created.getId());

        String markKey = "auth:apikey:removed:" + userId;
        assertThat(redis.getExpire(markKey)).isBetween(3_500L, 3_600L);
        redis.delete(markKey);
        String oldTicket = Long.parseLong(ticket.split(":")[0]) - 31 + ":";
        assertThatThrownBy(() -> apiKeyRedisStore.put(userId, oldTicket, keys)).isInstanceOf(ConcurrencyFailureException.class);
        assertThat(mirrored(created)).isFalse();
    }

    @Test
    @DisplayName("하나를 끊어도 남은 키는 그대로이고, 정지했다 살리면 주기 한 번에 돌아온다")
    void otherKeysAndReenabledUsersComeBack() {
        String userId = newUser();
        ApiKeyCreateResponse left = create(userId);
        ApiKeyCreateResponse revoked = create(userId);
        apiKeyService.revoke(userId, revoked.getId());
        assertThat(mirrored(left)).isTrue();
        redis.delete(mirrorKey(left));
        scheduler.syncLiveKeys();
        assertThat(mirrored(left)).isTrue();

        userService.toggleStatus(userId, ADMIN_ID);
        scheduler.syncLiveKeys();
        assertThat(mirrored(left)).isFalse();
        userService.toggleStatus(userId, ADMIN_ID);
        scheduler.syncLiveKeys();
        assertThat(mirrored(left)).isTrue();
        assertThat(mirrored(revoked)).isFalse();
    }

    @Test
    @DisplayName("거절과 장애의 로그에도 키 원문과 해시가 없다")
    void logsHaveNeitherRawKeyNorHash(final CapturedOutput output) throws Exception {
        String userId = newUser();
        List<ApiKeyCreateResponse> all = new ArrayList<>();
        for (int i = 0; i < 10; i++) {
            all.add(create(userId));
            if (i > 0) {
                apiKeyService.revoke(userId, all.get(i).getId());
            }
        }
        assertThat(codeOf(() -> create(userId))).isEqualTo(AuthErrorCode.API_KEY_CREATE_TOO_MANY);
        lateWrite(other -> other.inTransaction(service -> service.syncUser(userId)), QueryTimeoutException.class,
                () -> apiKeyService.revoke(userId, all.get(0).getId()));

        String logs = output.getAll();
        assertThat(logs.contains("API 키 끊음 - keyId: " + all.get(0).getId())).isTrue();
        for (ApiKeyCreateResponse created : all) {
            assertThat(logs.contains(created.getKey())).as("로그에 원문 없음").isFalse();
            assertThat(logs.contains(ApiKeyGenerator.hash(created.getKey()))).as("로그에 해시 없음").isFalse();
        }
    }
}
