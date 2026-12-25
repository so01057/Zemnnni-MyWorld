package com.zemnnni.auth.migration;

import com.zemnnni.auth.domain.auth.oauth2.OAuthEmailLink;
import com.zemnnni.auth.domain.user.entity.AuthProvider;
import com.zemnnni.auth.domain.user.entity.User;
import com.zemnnni.auth.domain.user.repository.UserRepository;
import com.zemnnni.auth.global.config.QuerydslConfig;
import com.zemnnni.common.audit.JpaAuditingAutoConfiguration;
import com.zemnnni.common.util.UlidUtils;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.ImportAutoConfiguration;
import org.springframework.boot.test.autoconfigure.jdbc.AutoConfigureTestDatabase;
import org.springframework.boot.test.autoconfigure.orm.jpa.DataJpaTest;
import org.springframework.context.annotation.Import;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : UserEmailMigrationTest
 * @작성일 : 2026-12-25
 * @설명 : V9(이메일 소문자 유일 인덱스, email_verified_yn CHECK)의 SQL 글을 읽어 순서와 내용을 확인하고,
 *        CHECK 문장은 메모리 DB(H2)에 그대로 걸어 Y/N이 아닌 값이 거절되는지 본다. 저장소의 이메일 조회가
 *        대소문자·공백이 섞인 기존 행도 찾고 그 행을 바꾸지 않는지도 함께 본다(T-82b).
 *        중복 세기(DO 블록)와 lower(btrim(email)) 인덱스는 PostgreSQL 문법이라 실제 DB 확인은 로컬 스택(verify:e2e)이 한다.
 */
@DataJpaTest(properties = {
        "spring.flyway.enabled=false",
        "spring.jpa.hibernate.ddl-auto=create-drop",
        "spring.jpa.properties.hibernate.show_sql=false",
        "spring.datasource.url=jdbc:h2:mem:t82bemail;DB_CLOSE_DELAY=-1",
        "spring.datasource.driver-class-name=org.h2.Driver",
        "spring.datasource.username=sa",
        "spring.datasource.password="
})
@AutoConfigureTestDatabase(replace = AutoConfigureTestDatabase.Replace.NONE)
@Transactional(propagation = Propagation.NOT_SUPPORTED)
@ImportAutoConfiguration(JpaAuditingAutoConfiguration.class)
@Import(QuerydslConfig.class)
class UserEmailMigrationTest {

    private static final String V9 = "db/migration/V9__user_email_lower_unique_verified_check.sql";
    private static final String COUNT_DUPLICATES = "GROUP BY lower(btrim(email)) HAVING count(*) > 1";
    private static final String STOP = "RAISE EXCEPTION";
    private static final String UNIQUE_INDEX = "CREATE UNIQUE INDEX uq_auth_users_email_lower ON auth_users (lower(btrim(email))) "
            + "WHERE btrim(email) <> '';";
    private static final String CHECK = "ALTER TABLE auth_users ADD CONSTRAINT ck_auth_users_email_verified_yn "
            + "CHECK (email_verified_yn IN ('Y', 'N'));";
    private static final String EMAIL = "hong@example.com";
    private static final String LEGACY_EMAIL = "  Hong@Example.COM ";

    @Autowired
    private UserRepository userRepository;

    @Autowired
    private JdbcTemplate jdbc;

    @BeforeEach
    void setUp() {
        userRepository.deleteAll();
        Integer existing = jdbc.queryForObject("SELECT count(*) FROM information_schema.table_constraints "
                + "WHERE upper(constraint_name) = 'CK_AUTH_USERS_EMAIL_VERIFIED_YN'", Integer.class);
        if (existing == null || existing == 0) {
            jdbc.execute(CHECK);
        }
    }

    private static User.UserBuilder<?, ?> user() {
        return User.builder().id(UlidUtils.generate()).nickname("홍길동").status("ACTIVE").useYn("Y")
                .authProvider(AuthProvider.KAKAO);
    }

    @Test
    @DisplayName("V9은 중복을 세어 0이 아니면 멈추고, 그 뒤에 인덱스와 CHECK를 건다")
    void v9StopsOnDuplicatesBeforeAddingConstraints() throws Exception {
        String statements = withoutComments(read(V9));

        assertThat(statements).contains(COUNT_DUPLICATES, "IF dup > 0 THEN", STOP, UNIQUE_INDEX, CHECK);
        assertThat(List.of(statements.indexOf(COUNT_DUPLICATES), statements.indexOf(STOP),
                statements.indexOf(UNIQUE_INDEX), statements.indexOf(CHECK))).isSorted().doesNotContain(-1);
    }

    @Test
    @DisplayName("V9은 멈출 때 이메일 값을 알리지 않고, 행의 값을 바꾸지 않고, 다른 칸과 다른 테이블을 건드리지 않는다")
    void v9ChangesNoRows() throws Exception {
        String statements = withoutComments(read(V9));

        assertThat(statements).doesNotContain("string_agg");
        assertThat(statements.toUpperCase()).doesNotContain("UPDATE", "INSERT", "DELETE", "DROP", "TRUNCATE", "USE_YN", "IDENTITY_VERIFIED",
                "WITHDRAWAL_SENT_YN");
        assertThat(Arrays.stream(statements.split("[^a-z_]+")).filter(word -> word.startsWith("auth_") || word.startsWith("portal_")))
                .containsOnly("auth_users");
        assertThat(count(statements, "ALTER TABLE ")).isEqualTo(1);
    }

    @Test
    @DisplayName("V9의 CHECK를 건 DB는 email_verified_yn에 Y와 N만 받는다")
    void checkRejectsValuesOtherThanYn() {
        userRepository.saveAndFlush(user().emailVerifiedYn("Y").build());
        userRepository.saveAndFlush(user().emailVerifiedYn("N").build());

        for (String value : new String[] {"X", "y", " ", ""}) {
            assertThatThrownBy(() -> userRepository.saveAndFlush(user().emailVerifiedYn(value).build()))
                    .as("'%s'", value)
                    .isInstanceOf(DataIntegrityViolationException.class);
        }
        assertThat(userRepository.count()).isEqualTo(2);
    }

    @Test
    @DisplayName("대소문자·공백이 섞인 기존 행이 있어도 맞춘 값으로 찾고, 그 행은 그대로 남는다")
    void lookupFindsLegacyRowAndLeavesItAsIs() {
        User legacy = userRepository.saveAndFlush(user().email(LEGACY_EMAIL).build());
        User other = userRepository.saveAndFlush(user().email("hong2@example.com").build());

        assertThat(userRepository.findAllByNormalizedEmail(OAuthEmailLink.normalize("HONG@example.com ")))
                .extracting(User::getId).containsExactly(legacy.getId());
        assertThat(userRepository.findAllByNormalizedEmail("hong2@example.com"))
                .extracting(User::getId).containsExactly(other.getId());
        assertThat(storedEmail(legacy.getId())).isEqualTo(LEGACY_EMAIL);
    }

    @Test
    @DisplayName("맞춘 값으로 저장한 새 행도 같은 조회로 찾는다. 조회에 넘기는 값은 자바가 맞춘 값이다")
    void lookupFindsNormalizedRow() {
        User saved = userRepository.saveAndFlush(user().email(OAuthEmailLink.normalize(" Hong@Example.COM ")).build());

        assertThat(saved.getEmail()).isEqualTo(EMAIL);
        assertThat(userRepository.findAllByNormalizedEmail(EMAIL)).extracting(User::getId).containsExactly(saved.getId());
        assertThat(userRepository.findAllByNormalizedEmail("Hong@Example.COM")).isEmpty();
    }

    @Test
    @DisplayName("이메일이 없거나 빈칸뿐인 행은 이메일 조회에 걸리지 않는다")
    void lookupSkipsRowsWithoutEmail() {
        userRepository.saveAndFlush(user().email(null).build());
        userRepository.saveAndFlush(user().email("   ").build());

        assertThat(userRepository.findAllByNormalizedEmail("")).isEmpty();
        assertThat(userRepository.findAllByNormalizedEmail(EMAIL)).isEmpty();
    }

    @Test
    @DisplayName("확인 표식 올리기도 대소문자·공백이 섞인 기존 행을 맞춘 값으로 찾고, 이메일은 그대로 둔다")
    @Transactional
    void markEmailVerifiedFindsLegacyRowAndKeepsEmail() {
        User legacy = userRepository.saveAndFlush(user().email(LEGACY_EMAIL).emailVerifiedYn("N").build());

        assertThat(userRepository.markEmailVerified(legacy.getId(), "other@example.com", AuthProvider.LOCAL)).isZero();
        assertThat(userRepository.markEmailVerified(legacy.getId(), "Hong@Example.com", AuthProvider.LOCAL)).isZero();
        assertThat(userRepository.markEmailVerified(legacy.getId(), EMAIL, AuthProvider.LOCAL)).isEqualTo(1);
        assertThat(storedEmail(legacy.getId())).isEqualTo(LEGACY_EMAIL);
        assertThat(jdbc.queryForObject("SELECT email_verified_yn FROM auth_users WHERE id = ?", String.class, legacy.getId()))
                .isEqualTo("Y");
    }

    @Test
    @DisplayName("저장된 이메일이 견줄 수 없는 이메일이면 확인 표식을 올리지 않는다")
    @Transactional
    void markEmailVerifiedSkipsNotComparableEmail() {
        String email = "홍길동@example.com";
        User account = userRepository.saveAndFlush(user().email(email).emailVerifiedYn("N").build());

        assertThat(userRepository.markEmailVerified(account.getId(), email, AuthProvider.LOCAL)).isZero();
        assertThat(jdbc.queryForObject("SELECT email_verified_yn FROM auth_users WHERE id = ?", String.class, account.getId()))
                .isEqualTo("N");
    }

    private String storedEmail(final String id) {
        return jdbc.queryForObject("SELECT email FROM auth_users WHERE id = ?", String.class, id);
    }

    private static long count(final String text, final String part) {
        return text.split(java.util.regex.Pattern.quote(part), -1).length - 1L;
    }

    private static String withoutComments(final String sql) {
        return sql.replace("\r\n", "\n").replaceAll("(?s)/\\*.*?\\*/", "");
    }

    private static String read(final String path) throws Exception {
        try (InputStream in = UserEmailMigrationTest.class.getClassLoader().getResourceAsStream(path)) {
            assertThat(in).as(path).isNotNull();
            return new String(in.readAllBytes(), StandardCharsets.UTF_8);
        }
    }
}
