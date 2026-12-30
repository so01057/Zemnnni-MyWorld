package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.LoggerContext;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.core.read.ListAppender;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyLogMaskTest
 * @작성일 : 2026-12-31
 * @설명 : 로그 줄, 끼워 넣는 값, 예외 문구에 든 키의 앞 8자 뒤를 가리는지 검증 (T-159b)
 */
class ApiKeyLogMaskTest {

    private final LoggerContext context = new LoggerContext();
    private final Logger logger = context.getLogger("made.up");
    private final ListAppender<ILoggingEvent> events = new ListAppender<>();

    @BeforeEach
    void setUp() {
        ApiKeyLogMask mask = new ApiKeyLogMask();
        mask.start();
        context.addTurboFilter(mask);
        events.start();
        logger.addAppender(events);
        logger.setLevel(Level.INFO);
    }

    @ParameterizedTest
    @CsvSource({"GET /a/mwk_abcdefgh/b?x=1, GET /a/mwk_abcd{redacted}/b?x=1", "k=mwk_abcdefgh&y=2, k=mwk_abcd{redacted}&y=2",
            "mwk_abcd.efgh-ij end, mwk_abcd{redacted} end", "mwk_ab.cdefgh, mwk_ab{redacted}", "mwk%5Fabcdefgh, mwk%5Fabcd{redacted}",
            "mwk%255fabcdefgh, mwk%255fabcd{redacted}", "mwk_abcd, mwk_abcd", "mwk_abcd{redacted}, mwk_abcd{redacted}", "mwk, mwk"})
    @DisplayName("앞 8자 뒤만 가리고, 이미 가린 값은 그대로 둔다")
    void masksAfterVisiblePrefix(final String text, final String expected) {
        assertThat(ApiKeyLogMask.mask(text)).isEqualTo(expected);
    }

    @Test
    @DisplayName("끼워 넣는 값과 예외 문구에 든 키도 가리고, 수준과 줄 수는 그대로다")
    void masksParametersAndExceptions() {
        logger.warn("값 {} 끝", "mwk_abcdefgh");
        logger.error("실패", new IllegalStateException("겉", new IllegalArgumentException("mwk_abcdefgh")));
        logger.error("실패 {}", "a", new IllegalStateException("mwk_abcdefgh"));

        assertThat(events.list).extracting(ILoggingEvent::getLevel).containsExactly(Level.WARN, Level.ERROR, Level.ERROR);
        assertThat(events.list).allSatisfy(event -> {
            assertThat(event.getFormattedMessage()).doesNotContain("efgh");
            assertThat(event.getThrowableProxy()).isNull();
        });
        assertThat(events.list.get(1).getFormattedMessage()).contains("실패", "IllegalStateException", "IllegalArgumentException");
    }

    @Test
    @DisplayName("키가 없는 줄은 건드리지 않고, 꺼진 수준의 줄은 되살리지 않는다")
    void leavesOtherLinesAlone() {
        IllegalStateException failure = new IllegalStateException("보통 오류");
        logger.error("보통 {}", "값", failure);
        logger.debug("mwk_abcdefgh");

        assertThat(events.list).hasSize(1);
        assertThat(events.list.get(0).getFormattedMessage()).isEqualTo("보통 값");
        assertThat(events.list.get(0).getThrowableProxy().getMessage()).isEqualTo("보통 오류");
    }
}
