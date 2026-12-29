package com.zemnnni.common.exception;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.LoggerContext;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.AutoConfigurations;
import org.springframework.boot.test.context.runner.ReactiveWebApplicationContextRunner;
import org.springframework.boot.test.context.runner.WebApplicationContextRunner;
import org.springframework.web.servlet.resource.PathResourceResolver;
import org.springframework.web.servlet.resource.ResourceHandlerUtils;

import java.util.UUID;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ResourceLogRedactorTest
 * @작성일 : 2026-12-30
 * @설명 : 자원 처리 로그의 주소를 공통 오류 로그와 같은 규칙으로 가리고 줄은 같은 로거에 같은 수준으로 남기는지,
 *        서블릿 서비스에만 한 번 붙는지 검증
 */
class ResourceLogRedactorTest {

    private static final AutoConfigurations COMMON = AutoConfigurations.of(ExceptionHandlingAutoConfiguration.class);

    /* 실행 때마다 새로 만드는 지어낸 값 */
    private final String madeUp = UUID.randomUUID().toString().replace("-", "");
    private final ListAppender<ILoggingEvent> logs = new ListAppender<>();

    @BeforeEach
    void setUp() {
        removeRedactor();
        logs.start();
        rootLogger().addAppender(logs);
    }

    @AfterEach
    void tearDown() {
        rootLogger().detachAppender(logs);
        removeRedactor();
    }

    @Test
    @DisplayName("자원 처리 경고의 주소를 가리고 까닭은 남긴다. 모양을 모르는 줄은 내용을 적지 않는다")
    void redactsResourceWarnings() {
        ResourceLogRedactor.install();

        ResourceHandlerUtils.shouldIgnoreInputPath("a/META-INF/" + madeUp + "/b?v=" + madeUp);
        LoggerFactory.getLogger(PathResourceResolver.class).warn("\"Resource path \"a/" + madeUp
                + "\" was successfully resolved but resource \"file [/srv/" + madeUp + "]\" is neither under the current location\"");
        LoggerFactory.getLogger(ResourceHandlerUtils.class).warn("something new " + madeUp);

        assertThat(logs.list).extracting(ILoggingEvent::getLevel).containsOnly(Level.WARN);
        assertThat(logs.list).extracting(ILoggingEvent::getLoggerName).containsExactly(ResourceHandlerUtils.class.getName(),
                PathResourceResolver.class.getName(), ResourceHandlerUtils.class.getName());
        assertThat(logs.list).extracting(ILoggingEvent::getFormattedMessage).containsExactly(
                "[ResourceLogRedactor] 자원 처리 경고 path=a/META-INF/{redacted}/b reason=Path with \"WEB-INF\" or \"META-INF\"",
                "[ResourceLogRedactor] 자원 처리 경고 path=a/{redacted} reason=Resource outside allowed locations",
                "[ResourceLogRedactor] 자원 처리 경고 reason=-");
    }

    @Test
    @DisplayName("다른 로거의 줄은 그대로 둔다")
    void leavesOtherLoggers() {
        ResourceLogRedactor.install();

        LoggerFactory.getLogger(ResourceLogRedactorTest.class).warn("그대로 남는 줄");

        assertThat(logs.list).extracting(ILoggingEvent::getFormattedMessage).containsExactly("그대로 남는 줄");
    }

    @Test
    @DisplayName("서블릿 서비스에는 여러 번 떠도 하나만 붙는다")
    void installedOnceInServletService() {
        new WebApplicationContextRunner().withConfiguration(COMMON).run(context -> assertThat(context).hasNotFailed());
        new WebApplicationContextRunner().withConfiguration(COMMON).run(context -> assertThat(context).hasNotFailed());

        assertThat(installed()).isEqualTo(1);
    }

    @Test
    @DisplayName("서블릿이 아닌 서비스에는 붙지 않고 그대로 뜬다")
    void notInstalledInReactiveService() {
        new ReactiveWebApplicationContextRunner().withConfiguration(COMMON).run(context -> assertThat(context).hasNotFailed());

        assertThat(installed()).isZero();
    }

    private static long installed() {
        return context().getTurboFilterList().stream().filter(ResourceLogRedactor.class::isInstance).count();
    }

    private static void removeRedactor() {
        context().getTurboFilterList().removeIf(ResourceLogRedactor.class::isInstance);
    }

    private static LoggerContext context() {
        return (LoggerContext) LoggerFactory.getILoggerFactory();
    }

    private static Logger rootLogger() {
        return context().getLogger(Logger.ROOT_LOGGER_NAME);
    }
}
