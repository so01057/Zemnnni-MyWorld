package com.zemnnni.auth.global;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import org.hibernate.engine.jdbc.spi.SqlExceptionHelper;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.slf4j.LoggerFactory;
import org.springframework.beans.factory.config.YamlPropertiesFactoryBean;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.core.io.ClassPathResource;

import java.sql.SQLException;
import java.util.Properties;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : SqlErrorLogSettingTest
 * @작성일 : 2026-12-25
 * @설명 : DB 제약 위반 때 Hibernate가 따로 남기는 로그 줄(넣으려던 값이 들어감)이 auth 설정으로 꺼져 있는지 본다 (T-66a)
 */
@ExtendWith(OutputCaptureExtension.class)
class SqlErrorLogSettingTest {

    private static final String EMAIL = "hong@example.com";
    private static final String LOGGER_NAME = SqlExceptionHelper.class.getName();

    private final Logger logger = (Logger) LoggerFactory.getLogger(LOGGER_NAME);
    private final Level before = logger.getLevel();

    @AfterEach
    void restore() {
        logger.setLevel(before);
    }

    private static String configuredLevel() {
        YamlPropertiesFactoryBean yaml = new YamlPropertiesFactoryBean();
        yaml.setResources(new ClassPathResource("application.yml"));
        Properties properties = yaml.getObject();
        return properties == null ? null : properties.getProperty("logging.level." + LOGGER_NAME);
    }

    private static void logUniqueViolation() {
        SQLException violation = new SQLException(
                "ERROR: duplicate key value violates unique constraint \"uq_auth_users_email\"\n"
                        + "  Detail: Key (email)=(" + EMAIL + ") already exists.", "23505");
        new SqlExceptionHelper(false).logExceptions(violation, "could not execute statement");
    }

    @Test
    @DisplayName("application.yml이 Hibernate의 SQL 오류 로거를 끈다")
    void applicationYmlTurnsTheLoggerOff() {
        assertThat(configuredLevel()).isEqualToIgnoringCase("OFF");
    }

    @Test
    @DisplayName("설정한 수준에서는 제약 위반 줄(이메일 포함)이 남지 않고, 끄지 않으면 남는다")
    void violationLineIsNotLoggedAtConfiguredLevel(final CapturedOutput output) {
        logger.setLevel(Level.toLevel(configuredLevel(), Level.DEBUG));
        logUniqueViolation();
        assertThat(output.getAll()).doesNotContain(EMAIL).doesNotContain("duplicate key value");

        /* 대조: 끄지 않았을 때 이 줄이 실제로 남는다는 것(위 확인이 빈 확인이 아님) */
        logger.setLevel(Level.WARN);
        logUniqueViolation();
        assertThat(output.getAll()).contains(EMAIL);
    }

    @Test
    @DisplayName("소셜 계정 제약 위반 줄(소셜 쪽 사용자 id 포함)도 설정한 수준에서는 남지 않고, 끄지 않으면 남는다 (T-66b)")
    void providerUidViolationLineIsNotLoggedAtConfiguredLevel(final CapturedOutput output) {
        String providerUid = "kakao-uid-9081726354";
        SQLException violation = new SQLException(
                "ERROR: duplicate key value violates unique constraint \"uq_user_oauth_provider_uid\"\n"
                        + "  Detail: Key (provider, provider_uid)=(KAKAO, " + providerUid + ") already exists.", "23505");

        logger.setLevel(Level.toLevel(configuredLevel(), Level.DEBUG));
        new SqlExceptionHelper(false).logExceptions(violation, "could not execute statement");
        assertThat(output.getAll()).doesNotContain(providerUid).doesNotContain("duplicate key value");

        logger.setLevel(Level.WARN);
        new SqlExceptionHelper(false).logExceptions(violation, "could not execute statement");
        assertThat(output.getAll()).contains(providerUid);
    }
}
