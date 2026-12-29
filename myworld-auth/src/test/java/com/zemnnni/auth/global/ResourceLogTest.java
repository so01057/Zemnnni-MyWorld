package com.zemnnni.auth.global;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.AppenderBase;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.slf4j.LoggerFactory;
import org.springframework.boot.SpringBootConfiguration;
import org.springframework.boot.autoconfigure.EnableAutoConfiguration;
import org.springframework.boot.autoconfigure.data.redis.RedisAutoConfiguration;
import org.springframework.boot.autoconfigure.data.redis.RedisRepositoriesAutoConfiguration;
import org.springframework.boot.autoconfigure.flyway.FlywayAutoConfiguration;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;
import org.springframework.boot.autoconfigure.orm.jpa.HibernateJpaAutoConfiguration;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.context.SpringBootTest.WebEnvironment;
import org.springframework.boot.test.system.CapturedOutput;
import org.springframework.boot.test.system.OutputCaptureExtension;
import org.springframework.boot.test.web.server.LocalServerPort;
import org.springframework.context.annotation.Bean;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.web.servlet.resource.ResourceHandlerUtils;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ResourceLogTest
 * @작성일 : 2026-12-30
 * @설명 : auth의 설정과 내장 서버로 띄워, 자원 처리 로그도 공통 오류 로그와 같은 규칙으로 가리고 줄은 남는지 검증
 */
@SpringBootTest(classes = ResourceLogTest.SlimAuthApp.class, webEnvironment = WebEnvironment.RANDOM_PORT)
@ExtendWith(OutputCaptureExtension.class)
class ResourceLogTest {

    @SpringBootConfiguration
    @EnableAutoConfiguration(exclude = {
            DataSourceAutoConfiguration.class, HibernateJpaAutoConfiguration.class, FlywayAutoConfiguration.class,
            RedisAutoConfiguration.class, RedisRepositoriesAutoConfiguration.class})
    static class SlimAuthApp {

        @Bean
        SecurityFilterChain openToAll(final HttpSecurity http) throws Exception {
            return http.authorizeHttpRequests(requests -> requests.anyRequest().permitAll()).build();
        }
    }

    @LocalServerPort
    private int port;

    /* 실행 때마다 새로 만드는 지어낸 값 */
    private final String madeUp = UUID.randomUUID().toString().replace("-", "");
    private final List<ILoggingEvent> events = new CopyOnWriteArrayList<>();
    private final AppenderBase<ILoggingEvent> appender = new AppenderBase<>() {
        @Override
        protected void append(final ILoggingEvent event) {
            events.add(event);
        }
    };

    @BeforeEach
    void attachLogs() {
        appender.start();
        resourceLogger().addAppender(appender);
    }

    @AfterEach
    void detachLogs() {
        resourceLogger().detachAppender(appender);
    }

    @Test
    @DisplayName("자원 처리 로그도 같은 규칙으로 가린다: 응답은 그대로 404이고, 같은 로거에 WARN 한 줄이 남는다")
    void redactsResourcePath(final CapturedOutput output) throws Exception {
        HttpResponse<String> response = HttpClient.newHttpClient().send(
                HttpRequest.newBuilder(URI.create("http://localhost:" + port + "/x/meta-inf/" + madeUp + "/a")).build(),
                HttpResponse.BodyHandlers.ofString());

        assertThat(response.statusCode()).isEqualTo(404);
        assertThat(events).hasSize(1);
        assertThat(events.get(0).getLevel()).isEqualTo(Level.WARN);
        assertThat(events.get(0).getFormattedMessage()).contains("자원 처리 경고 path=x/meta-inf/{redacted}/a reason=");
        assertThat(output.getAll()).doesNotContain(madeUp);
    }

    private static Logger resourceLogger() {
        return (Logger) LoggerFactory.getLogger(ResourceHandlerUtils.class);
    }
}
