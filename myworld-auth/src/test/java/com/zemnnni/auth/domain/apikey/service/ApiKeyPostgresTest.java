package com.zemnnni.auth.domain.apikey.service;

import com.zemnnni.auth.support.PostgresTestDatabase;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import javax.sql.DataSource;
import java.sql.SQLException;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyPostgresTest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키의 시험(ApiKeyScenarios)을 실제 PostgreSQL에서 돌리고 V12와 V13 마이그레이션을 본다(T-159a, T-159g).
 *        빈 DB에 처음부터 세우는 것은 이 시험의 컨텍스트가 뜨면서 하고, 엔티티와 맞는지는 Hibernate가 확인한다(ddl-auto=validate).
 *        ./gradlew :myworld-auth:postgresTest 로 돌린다.
 */
@Tag("postgres")
@Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
@DataJpaTest(properties = {
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.jpa.hibernate.ddl-auto=validate"
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
class ApiKeyPostgresTest extends ApiKeyScenarios {

    private static final PostgresTestDatabase DATABASE = new PostgresTestDatabase();

    @Autowired private DataSource dataSource;

    @DynamicPropertySource
    static void database(final DynamicPropertyRegistry registry) throws SQLException {
        DATABASE.create(registry);
    }

    @AfterAll
    static void dropDatabase() throws SQLException {
        DATABASE.drop();
    }

    private Flyway flywayTo(final String schema, final String target) {
        return Flyway.configure().dataSource(dataSource).schemas(schema).target(target).load();
    }

    @Test
    @DisplayName("V11까지 온 DB에 V12를 더해도 이미 있는 사용자는 그대로고, 키 표가 생긴다")
    void migratesFromCurrentSchema() {
        flywayTo("t159a_before", "11").migrate();
        jdbcTemplate.update("INSERT INTO t159a_before.auth_users (id, nickname, status, use_yn, identity_verified, auth_provider)"
                + " VALUES ('made-up-user', 't159a', 'ACTIVE', 'Y', 'N', 'LOCAL')");

        assertThat(flywayTo("t159a_before", "12").migrate().migrationsExecuted).isEqualTo(1);

        assertThat(jdbcTemplate.queryForObject("SELECT nickname FROM t159a_before.auth_users WHERE id = 'made-up-user'", String.class))
                .isEqualTo("t159a");
        jdbcTemplate.update("INSERT INTO t159a_before.auth_api_key (id, user_id, name, key_hash, key_prefix, scopes)"
                + " VALUES ('made-up-key', 'made-up-user', '내 PC', 'made-up-hash', 'mwk_test', 'notify:send')");
        assertThat(jdbcTemplate.queryForObject("SELECT count(*) FROM t159a_before.auth_api_key WHERE revoked_dt IS NULL", Integer.class))
                .isEqualTo(1);
    }

    @Test
    @DisplayName("V12까지 온 DB에 V13을 더하면 이미 있는 키는 알린 것이 되고, 그 뒤에 넣은 키만 보낼 목록에 든다")
    void existingKeysCountAsNotified() {
        flywayTo("t159g_before", "12").migrate();
        jdbcTemplate.update("INSERT INTO t159g_before.auth_users (id, nickname, status, use_yn, identity_verified, auth_provider)"
                + " VALUES ('made-up-user', 't159g', 'ACTIVE', 'Y', 'N', 'LOCAL')");
        insertKey("made-up-old");

        assertThat(flywayTo("t159g_before", "13").migrate().migrationsExecuted).isEqualTo(1);
        insertKey("made-up-new");

        assertThat(jdbcTemplate.queryForList("SELECT id FROM t159g_before.auth_api_key WHERE notified_dt IS NULL", String.class))
                .containsExactly("made-up-new");
        assertThat(jdbcTemplate.queryForObject("SELECT name FROM t159g_before.auth_api_key WHERE id = 'made-up-old'", String.class))
                .isEqualTo("내 PC");
    }

    private void insertKey(final String id) {
        jdbcTemplate.update("INSERT INTO t159g_before.auth_api_key (id, user_id, name, key_hash, key_prefix, scopes)"
                + " VALUES (?, 'made-up-user', '내 PC', ?, 'mwk_test', 'notify:send')", id, id);
    }
}
