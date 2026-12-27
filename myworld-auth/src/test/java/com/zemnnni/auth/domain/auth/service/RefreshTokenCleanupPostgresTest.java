package com.zemnnni.auth.domain.auth.service;

import com.zemnnni.auth.domain.auth.support.UserRowLockTimeoutException;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.SQLException;
import java.sql.Statement;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenCleanupPostgresTest
 * @작성일 : 2026-12-27
 * @설명 : 리프레시 토큰 정리 배치(T-135)를 실제 PostgreSQL에서 본다. 전체 끊기·갱신·탈퇴와 겹칠 때,
 *        두 서버가 함께 돌 때, 행이 100만 개일 때 한 묶음에 걸리는 시간이다.
 *        시험용 DB를 따로 만들어 Flyway로 표를 세우고 끝나면 지운다. ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@DataJpaTest(properties = "spring.jpa.properties.hibernate.show_sql=false")
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
class RefreshTokenCleanupPostgresTest extends RefreshTokenCleanupOverlapTest {

    private static final String LOCAL_URL = "jdbc:postgresql://127\\.0\\.0\\.1:\\d{1,5}/[a-z0-9_]+";
    private static final String DATABASE = "myworld_auth_it_" + UlidUtils.generate().toLowerCase();
    private static final Pattern FINISHED = Pattern.compile("리프레시 토큰 정리 끝 - 지움: (\\d+)건, 걸린 시간: (\\d+)ms");
    private static final long BATCH_LIMIT_MS = 1_000;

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

    @Autowired private JdbcTemplate jdbcTemplate;

    /* expiredEvery번째 행마다 8일 전에 만료된 것으로, 나머지는 10일 남은 것으로 만든다. 토큰 주인은 사용자 999명이다 */
    private void insertTokens(final int count, final int expiredEvery) {
        jdbcTemplate.update("INSERT INTO auth_users (id, auth_provider, identity_verified, nickname, status, use_yn)"
                + " SELECT 'user-' || g, 'LOCAL', 'N', 't135', 'ACTIVE', 'Y' FROM generate_series(1, 999) g");
        LocalDateTime now = now();
        jdbcTemplate.update("INSERT INTO auth_refresh_token (id, user_id, token_hash, expires_dt, absolute_expires_dt, revoked_yn)"
                + " SELECT 'token-' || g, 'user-' || (1 + g % 999), 'made-up-' || g,"
                + " CASE WHEN g % ? = 0 THEN ?::timestamp ELSE ?::timestamp END, ?::timestamp, 'Y'"
                + " FROM generate_series(1, ?) g",
                expiredEvery, now.minusDays(8), now.plusDays(10), now.plusDays(60), count);
    }

    @Test
    @DisplayName("두 서버가 함께 돌아도 오류 없이 나눠 지우고, 만료 전의 토큰은 남는다")
    void twoServersAtOnce(final CapturedOutput output) throws Exception {
        insertTokens(20_000, 2);
        RefreshTokenCleanupScheduler other = new RefreshTokenCleanupScheduler(refreshTokenRepository, transactionManager, clock);
        CyclicBarrier barrier = new CyclicBarrier(2);
        ExecutorService pool = Executors.newFixedThreadPool(2);
        try {
            List<Future<?>> runs = new ArrayList<>();
            for (RefreshTokenCleanupScheduler server : List.of(scheduler, other)) {
                runs.add(pool.submit(() -> {
                    barrier.await(10, TimeUnit.SECONDS);
                    server.deleteOldTokens();
                    return null;
                }));
            }
            for (Future<?> run : runs) {
                run.get(60, TimeUnit.SECONDS);
            }
        } finally {
            pool.shutdownNow();
        }

        Matcher finished = FINISHED.matcher(output.getAll());
        int servers = 0;
        int deleted = 0;
        while (finished.find()) {
            servers++;
            deleted += Integer.parseInt(finished.group(1));
        }
        assertThat(servers).isEqualTo(2);
        assertThat(deleted).isEqualTo(10_000);
        assertThat(output.getAll()).doesNotContain("리프레시 토큰 정리 실패");
        assertThat(refreshTokenRepository.count()).isEqualTo(10_000);
    }

    @Test
    @DisplayName("행이 100만 개여도 표를 끝까지 훑는 한 묶음이 1초를 넘지 않는다")
    void oneBatchOverMillionRows(final CapturedOutput output) {
        insertTokens(1_000_000, 1_100);
        jdbcTemplate.execute("ANALYZE auth_refresh_token");

        scheduler.deleteOldTokens();

        Matcher finished = FINISHED.matcher(output.getAll());
        assertThat(finished.find()).isTrue();
        assertThat(Integer.parseInt(finished.group(1))).isEqualTo(909);
        assertThat(Long.parseLong(finished.group(2))).isLessThan(BATCH_LIMIT_MS);
        assertThat(refreshTokenRepository.count()).isEqualTo(999_091);
    }

    @Test
    @DisplayName("사용자 행을 제한 시간 안에 잠그지 못하면 탈퇴는 AUTH048로 끝나고 아무것도 바뀌지 않는다")
    void withdrawalGivesUpWhenUserRowIsBusy() throws Exception {
        refreshTokenService.issue(userId);
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        ExecutorService pool = Executors.newSingleThreadExecutor();
        try {
            Future<?> holder = pool.submit(() -> new TransactionTemplate(transactionManager).executeWithoutResult(tx -> {
                refreshTokenRepository.lockUser(userId);
                held.countDown();
                awaitUpTo30Seconds(release);
            }));
            assertThat(held.await(10, TimeUnit.SECONDS)).isTrue();

            assertThatThrownBy(() -> userWithdrawalService.withdraw(userId))
                    .isInstanceOf(UserRowLockTimeoutException.class)
                    .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.SESSION_BUSY);

            release.countDown();
            holder.get(10, TimeUnit.SECONDS);
        } finally {
            release.countDown();
            pool.shutdownNow();
        }
        assertThat(refreshTokenRepository.count()).isEqualTo(1);
        assertThat(userRepository.findById(userId).orElseThrow().getStatus()).isEqualTo("ACTIVE");
        verify(logoutTimeRecorder, never()).record(userId);
    }

    private static void awaitUpTo30Seconds(final CountDownLatch latch) {
        try {
            latch.await(30, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }
}
