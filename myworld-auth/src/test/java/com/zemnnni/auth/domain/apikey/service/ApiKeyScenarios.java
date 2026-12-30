package com.zemnnni.auth.domain.apikey.service;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateRequest;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyCreateResponse;
import com.zemnnni.auth.domain.apikey.dto.ApiKeyResponse;
import com.zemnnni.auth.domain.apikey.entity.ApiKey;
import com.zemnnni.auth.domain.apikey.repository.ApiKeyRepository;
import com.zemnnni.auth.domain.apikey.support.ApiKeyCreateLimiter;
import com.zemnnni.auth.domain.apikey.support.ApiKeyRedisStore;
import com.zemnnni.auth.domain.apikey.support.FakeApiKeyRedis;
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
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Import;
import org.springframework.data.redis.RedisConnectionFailureException;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDateTime;
import java.time.temporal.ChronoUnit;
import java.util.Arrays;
import java.util.Collections;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyScenarios
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키(T-159a)의 시험. 같은 시험을 메모리 DB(ApiKeyServiceTest)와 실제 PostgreSQL(ApiKeyPostgresTest)에서 돌린다.
 *        Redis는 메모리의 표로 흉내 낸다. 키 원문은 실행 때 만들어지고 시험 출력에 남기지 않는다.
 */
@ExtendWith(OutputCaptureExtension.class)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import({QuerydslConfig.class, ApiKeyService.class, ApiKeySyncScheduler.class, ApiKeyRedisStore.class, ApiKeyCreateLimiter.class,
        ApiKeyCleanupScheduler.class, UserRowLock.class,
        UserService.class, UserWithdrawalService.class, UserRoleResolver.class, LastAdminGuard.class, LogoutTimeRecorder.class,
        LoginAttemptLimiter.class, ApiKeyScenarios.TestBeans.class})
abstract class ApiKeyScenarios {

    private static final String ADMIN_ID = "made-up-admin";
    /* 겹친 쪽이 잠금을 기다리는 데까지 갈 시간. Redis 작업의 제한 시간(2초)보다 짧다 */
    private static final long OVERLAP_MS = 500;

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
    }

    @Autowired ApiKeyService apiKeyService;
    @Autowired ApiKeySyncScheduler scheduler;
    @Autowired ApiKeyCleanupScheduler cleanupScheduler;
    @Autowired ApiKeyRepository apiKeyRepository;
    @Autowired UserRepository userRepository;
    @Autowired UserService userService;
    @Autowired UserWithdrawalService userWithdrawalService;
    @Autowired JdbcTemplate jdbcTemplate;

    @MockBean StringRedisTemplate stringRedisTemplate;
    @MockBean PasswordEncoder passwordEncoder;

    private final FakeApiKeyRedis fake = new FakeApiKeyRedis();
    private final Map<String, String> redis = fake.values;

    private String userId;
    private String otherId;

    @BeforeEach
    void setUp() {
        fake.install(stringRedisTemplate);
        apiKeyRepository.deleteAllInBatch();
        userRepository.deleteAllInBatch();
        userId = newUser();
        otherId = newUser();
    }

    private String newUser() {
        return userRepository.save(User.builder().id(UlidUtils.generate()).nickname("t159a").status("ACTIVE").useYn(YnUtils.Y).build()).getId();
    }

    private ApiKeyCreateResponse create(final String owner) {
        return apiKeyService.create(owner, new ApiKeyCreateRequest("내 PC", List.of("notify:send")));
    }

    private static String redisKey(final ApiKeyCreateResponse created) {
        return "auth:apikey:" + sha256(created.getKey());
    }

    private static String sha256(final String value) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(value.getBytes(StandardCharsets.UTF_8)));
        } catch (java.security.NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void assertRejected(final Runnable work, final AuthErrorCode expected) {
        assertThatThrownBy(work::run).isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(expected);
    }

    @Test
    @DisplayName("만들면 원문은 답에만 있고, DB와 Redis에는 해시만 있다")
    void createKeepsOnlyHash() throws Exception {
        ApiKeyCreateResponse created = create(userId);

        assertThat(created.getKey().matches("mwk_[0-9A-Za-z]{43}")).as("키 모양").isTrue();
        assertThat(created.getKey().startsWith(created.getKeyPrefix())).isTrue();
        assertThat(created.getKeyPrefix()).hasSize(8);
        assertThat(created.getScopes()).containsExactly("notify:send");

        Map<String, Object> row = jdbcTemplate.queryForMap("SELECT * FROM auth_api_key WHERE id = ?", created.getId());
        assertThat(row.values().stream().noneMatch(value -> String.valueOf(value).contains(created.getKey()))).as("DB에 원문 없음").isTrue();
        assertThat(row.get("key_hash").equals(sha256(created.getKey()))).as("DB에 해시").isTrue();

        assertThat(redis.toString().contains(created.getKey())).as("Redis에 원문 없음").isFalse();
        JsonNode stored = new ObjectMapper().readTree(redis.get(redisKey(created)));
        assertThat(stored.properties().stream().map(Map.Entry::getKey)).containsExactlyInAnyOrder("userId", "keyId", "scopes");
        assertThat(stored.get("userId").asText()).isEqualTo(userId);
        assertThat(stored.get("keyId").asText()).isEqualTo(created.getId());
        assertThat(stored.get("scopes").toString()).isEqualTo("[\"notify:send\"]");
        assertThat(fake.ttls.get(redisKey(created))).isEqualTo(Duration.ofMinutes(15));
    }

    @Test
    @DisplayName("목록은 내 살아 있는 키만 새것부터 보인다")
    void listShowsOwnLiveKeys() {
        ApiKeyCreateResponse first = create(userId);
        ApiKeyCreateResponse revoked = create(userId);
        ApiKeyCreateResponse last = create(userId);
        create(otherId);
        jdbcTemplate.update("UPDATE auth_api_key SET create_dt = ? WHERE id = ?", LocalDateTime.now().minusDays(1), first.getId());
        apiKeyService.revoke(userId, revoked.getId());

        List<ApiKeyResponse> keys = apiKeyService.getLiveKeys(userId);

        assertThat(keys).extracting(ApiKeyResponse::getId).containsExactly(last.getId(), first.getId());
        assertThat(keys.get(0).getCreateDt()).isNotNull();
        assertThat(keys.get(0).getLastUsedDt()).isNull();
    }

    @Test
    @DisplayName("끊으면 Redis에서 바로 사라지고 주기가 돌아도 돌아오지 않는다. Redis가 비워지면 살아 있는 키만 돌아온다")
    void onlyLiveKeysComeBack() {
        ApiKeyCreateResponse live = create(userId);
        ApiKeyCreateResponse revoked = create(userId);

        apiKeyService.revoke(userId, revoked.getId());
        assertThat(fake.mirroredKeys().equals(List.of(redisKey(live)))).as("끊은 키만 사라짐").isTrue();

        redis.clear();
        scheduler.syncLiveKeys();
        assertThat(fake.mirroredKeys().equals(List.of(redisKey(live)))).as("살아 있는 키만 돌아옴").isTrue();
    }

    @Test
    @DisplayName("정지하면 Redis에서 바로 사라지고, 다시 살리면 다음 주기에 돌아온다")
    void disabledUsersKeysLeaveRedis() {
        ApiKeyCreateResponse created = create(userId);

        userService.toggleStatus(userId, ADMIN_ID);
        assertThat(redis.containsKey(redisKey(created))).isFalse();
        scheduler.syncLiveKeys();
        assertThat(redis.containsKey(redisKey(created))).as("정지된 동안에는 돌아오지 않음").isFalse();
        assertRejected(() -> create(userId), AuthErrorCode.ACCOUNT_DISABLED);

        userService.toggleStatus(userId, ADMIN_ID);
        scheduler.syncLiveKeys();
        assertThat(redis.containsKey(redisKey(created))).isTrue();
    }

    @Test
    @DisplayName("탈퇴하면 그 사용자의 키만 DB와 Redis에서 지워진다")
    void withdrawalDeletesKeys() {
        ApiKeyCreateResponse gone = create(userId);
        ApiKeyCreateResponse others = create(otherId);
        apiKeyService.revoke(userId, create(userId).getId());

        userWithdrawalService.withdraw(userId);

        assertThat(redis.containsKey(redisKey(gone))).isFalse();
        assertThat(redis.containsKey(redisKey(others))).isTrue();
        assertThat(apiKeyRepository.findAll()).extracting(ApiKey::getUserId).containsExactly(otherId);
    }

    @Test
    @DisplayName("살아 있는 키는 10개까지. 하나를 끊으면 다시 만들 수 있다")
    void liveKeysAreLimited() {
        ApiKeyCreateResponse first = create(userId);
        for (int i = 1; i < 10; i++) {
            create(userId);
        }
        assertRejected(() -> create(userId), AuthErrorCode.API_KEY_LIMIT_EXCEEDED);
        create(otherId);

        apiKeyService.revoke(userId, first.getId());
        assertRejected(() -> create(userId), AuthErrorCode.API_KEY_CREATE_TOO_MANY);
        assertThat(apiKeyService.getLiveKeys(userId)).hasSize(9);
        fake.creates.clear();
        create(userId);
        assertThat(apiKeyService.getLiveKeys(userId)).hasSize(10);
    }

    @Test
    @DisplayName("끊은 지 30일이 지난 행만 지운다. 산 키와 최근에 끊은 키는 남고, 묶음보다 많아도 다 지운다")
    void cleanupDeletesOnlyOldRevokedKeys() {
        ApiKeyCreateResponse live = create(userId);
        ApiKeyCreateResponse recent = create(userId);
        ApiKeyCreateResponse old = create(otherId);
        apiKeyService.revoke(userId, recent.getId());
        apiKeyService.revoke(otherId, old.getId());
        jdbcTemplate.update("UPDATE auth_api_key SET create_dt = ? WHERE id = ?", LocalDateTime.now().minusDays(400), live.getId());
        jdbcTemplate.update("UPDATE auth_api_key SET revoked_dt = ? WHERE id = ?", LocalDateTime.now().minusDays(30).plusMinutes(5), recent.getId());
        jdbcTemplate.update("UPDATE auth_api_key SET revoked_dt = ? WHERE id = ?", LocalDateTime.now().minusDays(30).minusMinutes(5), old.getId());
        addOldRevokedKeys(ApiKeyCleanupScheduler.BATCH_SIZE + 1);

        cleanupScheduler.deleteOldRevokedKeys();

        assertThat(apiKeyRepository.findAll()).extracting(ApiKey::getId).containsExactlyInAnyOrder(live.getId(), recent.getId());
    }

    @Test
    @DisplayName("정리 둘이 겹쳐 돌아도 실패하지 않고 오래된 행이 모두 지워진다")
    void overlappingCleanupsAreHarmless(final CapturedOutput output) {
        ApiKeyCreateResponse live = create(userId);
        addOldRevokedKeys(ApiKeyCleanupScheduler.BATCH_SIZE * 2);

        CompletableFuture<?>[] runs = new CompletableFuture<?>[2];
        Arrays.setAll(runs, i -> CompletableFuture.runAsync(cleanupScheduler::deleteOldRevokedKeys));
        CompletableFuture.allOf(runs).join();
        /* 건너뛴 묶음이 있으면 다음 회차가 지운다 */
        cleanupScheduler.deleteOldRevokedKeys();

        assertThat(output.getAll().contains("정리 실패")).isFalse();
        assertThat(apiKeyRepository.findAll()).extracting(ApiKey::getId).containsExactly(live.getId());
    }

    private void addOldRevokedKeys(final int count) {
        LocalDateTime revokedDt = LocalDateTime.now().minusDays(31);
        jdbcTemplate.batchUpdate("INSERT INTO auth_api_key (id, user_id, name, key_hash, key_prefix, scopes, revoked_dt)"
                        + " VALUES (?, ?, 'old', ?, 'mwk_test', 'notify:send', ?)",
                java.util.stream.IntStream.range(0, count).mapToObj(i -> new Object[]{UlidUtils.generate(), otherId, "made-up-" + i, revokedDt}).toList());
    }

    @Test
    @DisplayName("모르는 권한, 빈 권한, 맞지 않는 이름은 거절하고 아무것도 만들지 않는다")
    void invalidRequestsAreRejected() {
        List<String> known = List.of("notify:send");
        assertCreateRejected("이름", List.of("notify:send", "notify:read"), AuthErrorCode.API_KEY_SCOPE_UNKNOWN);
        assertCreateRejected("이름", Collections.singletonList(null), AuthErrorCode.API_KEY_SCOPE_UNKNOWN);
        assertCreateRejected("이름", List.of(), AuthErrorCode.REQUIRED_FIELD_MISSING);
        assertCreateRejected("이름", null, AuthErrorCode.REQUIRED_FIELD_MISSING);
        assertCreateRejected("  ", known, AuthErrorCode.REQUIRED_FIELD_MISSING);
        assertCreateRejected(null, known, AuthErrorCode.REQUIRED_FIELD_MISSING);
        assertCreateRejected("가".repeat(41), known, AuthErrorCode.FIELD_TOO_LONG);
        assertCreateRejected("a\nb", known, AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertThat(apiKeyRepository.count()).isZero();

        ApiKeyCreateResponse created = apiKeyService.create(userId,
                new ApiKeyCreateRequest(" " + "가".repeat(40) + " ", List.of("notify:send", "notify:send")));
        assertThat(created.getName()).isEqualTo("가".repeat(40));
        assertThat(created.getScopes()).containsExactly("notify:send");
    }

    private void assertCreateRejected(final String name, final List<String> scopes, final AuthErrorCode expected) {
        assertRejected(() -> apiKeyService.create(userId, new ApiKeyCreateRequest(name, scopes)), expected);
    }

    @Test
    @DisplayName("남의 키, 없는 키, 이미 끊은 키를 끊으면 똑같이 404이고 남의 키는 그대로다")
    void onlyOwnLiveKeyCanBeRevoked() {
        ApiKeyCreateResponse others = create(otherId);
        ApiKeyCreateResponse own = create(userId);
        apiKeyService.revoke(userId, own.getId());

        for (String id : List.of(others.getId(), "no-such-key", own.getId())) {
            assertRejected(() -> apiKeyService.revoke(userId, id), AuthErrorCode.API_KEY_NOT_FOUND);
        }
        assertThat(redis.containsKey(redisKey(others))).isTrue();
        assertThat(apiKeyService.getLiveKeys(otherId)).hasSize(1);
    }

    @Test
    @DisplayName("마지막으로 쓴 시각을 DB로 옮긴다. 더 이른 시각과 읽지 못할 값은 옮기지 않고, 앞선 시계의 시각은 지금으로 적는다")
    void lastUsedTimeMovesToDatabase() {
        ApiKeyCreateResponse created = create(userId);
        ApiKeyCreateResponse unused = create(userId);
        Instant usedAt = Instant.now().minusSeconds(60).truncatedTo(ChronoUnit.MILLIS);
        LocalDateTime expected = LocalDateTime.ofInstant(usedAt, Clock.systemDefaultZone().getZone());

        sync(created, String.valueOf(usedAt.toEpochMilli()));
        assertThat(lastUsed(created)).isEqualTo(expected);
        assertThat(lastUsed(unused)).isNull();

        sync(created, String.valueOf(usedAt.minusSeconds(600).toEpochMilli()));
        assertThat(lastUsed(created)).isEqualTo(expected);
        sync(created, "not-a-number");
        assertThat(lastUsed(created)).isEqualTo(expected);

        sync(created, String.valueOf(Instant.now().plusSeconds(3600).toEpochMilli()));
        assertThat(lastUsed(created)).isAfter(expected).isBeforeOrEqualTo(LocalDateTime.now());
    }

    private void sync(final ApiKeyCreateResponse created, final String usedMillis) {
        redis.put("auth:apikey:used:" + created.getId(), usedMillis);
        scheduler.syncLiveKeys();
    }

    private LocalDateTime lastUsed(final ApiKeyCreateResponse created) {
        return apiKeyRepository.findById(created.getId()).orElseThrow().getLastUsedDt();
    }

    @Test
    @DisplayName("Redis를 고치지 못하면 만들기, 끊기, 정지는 되돌려지고, 탈퇴는 끝까지 한다")
    void redisOutage() {
        ApiKeyCreateResponse created = create(userId);
        fake.down = true;

        assertRejected(() -> create(userId), AuthErrorCode.API_KEY_CREATE_UNAVAILABLE);
        assertThatThrownBy(() -> apiKeyService.revoke(userId, created.getId())).isInstanceOf(RedisConnectionFailureException.class);
        assertThatThrownBy(() -> userService.toggleStatus(userId, ADMIN_ID)).isInstanceOf(RedisConnectionFailureException.class);
        assertThat(apiKeyService.getLiveKeys(userId)).extracting(ApiKeyResponse::getId).containsExactly(created.getId());
        assertThat(userRepository.findById(userId).orElseThrow().getUseYn()).isEqualTo(YnUtils.Y);
        scheduler.syncLiveKeys();

        userWithdrawalService.withdraw(userId);
        assertThat(apiKeyRepository.count()).isZero();
    }

    @Test
    @DisplayName("Redis에 다시 쓰는 중에 끊어도, 끊는 중에 다시 써도 끊은 키는 남지 않는다")
    void revokeOverlappingSync() throws Exception {
        ApiKeyCreateResponse first = create(userId);
        CompletableFuture<CompletableFuture<Void>> revoking = new CompletableFuture<>();
        fake.beforeNextWrite(() -> revoking.complete(startAndOverlap(() -> apiKeyService.revoke(userId, first.getId()))));
        apiKeyService.syncUser(userId);
        revoking.get(10, TimeUnit.SECONDS).get(10, TimeUnit.SECONDS);
        assertThat(redis.containsKey(redisKey(first))).isFalse();

        ApiKeyCreateResponse second = create(userId);
        CompletableFuture<CompletableFuture<Void>> syncing = new CompletableFuture<>();
        fake.afterNextRemove(() -> syncing.complete(startAndOverlap(() -> apiKeyService.syncUser(userId))));
        apiKeyService.revoke(userId, second.getId());
        syncing.get(10, TimeUnit.SECONDS).get(10, TimeUnit.SECONDS);
        assertThat(redis.containsKey(redisKey(second))).isFalse();
    }

    /* 일을 다른 스레드에서 시작하고, 앞의 일이 끝나지 않은 동안 그 일이 끝나지 못하는 것을 본다 */
    private static CompletableFuture<Void> startAndOverlap(final Runnable work) {
        CompletableFuture<Void> running = CompletableFuture.runAsync(work);
        try {
            Thread.sleep(OVERLAP_MS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
        assertThat(running.isDone()).as("앞의 일을 기다림").isFalse();
        return running;
    }

    @Test
    @DisplayName("동시에 만들어도 10개를 넘지 않는다")
    void overlappingCreatesStayWithinLimit() {
        for (int i = 0; i < 9; i++) {
            create(userId);
        }
        CompletableFuture<?>[] creates = new CompletableFuture<?>[4];
        Arrays.setAll(creates, i -> CompletableFuture.runAsync(() -> create(userId)).handle((ok, failure) -> null));
        CompletableFuture.allOf(creates).join();

        assertThat(apiKeyService.getLiveKeys(userId)).hasSize(10);
    }

    @Test
    @DisplayName("로그에는 키 원문도 해시도 없고 키 id만 있다")
    void logsHaveNeitherRawKeyNorHash(final CapturedOutput output) {
        ApiKeyCreateResponse revoked = create(userId);
        ApiKeyCreateResponse left = create(userId);
        apiKeyService.revoke(userId, revoked.getId());
        sync(left, "not-a-number");
        fake.down = true;
        scheduler.syncLiveKeys();
        assertThatThrownBy(() -> apiKeyService.revoke(userId, left.getId())).isInstanceOf(RedisConnectionFailureException.class);
        userWithdrawalService.withdraw(userId);

        String logs = output.getAll();
        assertThat(logs.contains("API 키 만듦 - keyId: " + revoked.getId())).isTrue();
        assertThat(logs.contains("API 키 끊음 - keyId: " + revoked.getId())).isTrue();
        for (ApiKeyCreateResponse created : List.of(revoked, left)) {
            assertThat(logs.contains(created.getKey())).as("로그에 원문 없음").isFalse();
            assertThat(logs.contains(sha256(created.getKey()))).as("로그에 해시 없음").isFalse();
        }
    }
}
