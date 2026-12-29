package com.zemnnni.common.exception;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.LoggerContext;
import ch.qos.logback.classic.turbo.TurboFilter;
import ch.qos.logback.core.spi.FilterReply;
import org.slf4j.LoggerFactory;
import org.slf4j.Marker;
import org.slf4j.MarkerFactory;

import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : ResourceLogRedactor
 * @작성일 : 2026-12-30
 * @설명 : Spring의 자원 처리 로거(LOGGERS)가 WARN 이상으로 남기는 줄의 주소를 공통 오류 로그와 같은 규칙(GlobalExceptionHandler.redactPath)으로
 *        가려, 같은 로거에 같은 수준으로 남긴다. 나머지 로거와 DEBUG 이하는 그대로 둔다. 모양을 모르는 줄은 내용을 적지 않는다.
 *        게이트웨이(WebFlux)의 같은 줄은 게이트웨이의 FrameworkLogRedactor가 가린다. 규칙을 바꾸면 두 곳을 함께 바꾼다.
 */
class ResourceLogRedactor extends TurboFilter {

    private static final Set<String> LOGGERS = Set.of(
            "org.springframework.web.servlet.resource.ResourceHandlerUtils",
            "org.springframework.web.servlet.resource.PathResourceResolver");

    private static final String FQCN = Logger.class.getName();
    private static final Marker REDACTED = MarkerFactory.getMarker("RESOURCE_REDACTED");

    /* 예: "Path with "WEB-INF" or "META-INF": [a/b]". Spring이 줄 전체를 따옴표로 감싼다 */
    private static final Pattern REJECTED = Pattern.compile("^\"?(Path (?:with \"WEB-INF\" or \"META-INF\""
            + "|represents URL or has \"url:\" prefix|contains \"\\.\\./\" after call to StringUtils#cleanPath)): \\[(.*)]\"?$", Pattern.DOTALL);
    private static final Pattern OUTSIDE = Pattern.compile("^\"?Resource path \"(.*?)\" was successfully resolved but resource ", Pattern.DOTALL);

    /* 이미 붙어 있으면 다시 붙이지 않는다. logback이 아닌 로그 구현이면 아무것도 하지 않는다 */
    static void install() {
        if (LoggerFactory.getILoggerFactory() instanceof LoggerContext logs
                && logs.getTurboFilterList().stream().noneMatch(ResourceLogRedactor.class::isInstance)) {
            ResourceLogRedactor redactor = new ResourceLogRedactor();
            redactor.start();
            logs.addTurboFilter(redactor);
        }
    }

    @Override
    public FilterReply decide(final Marker marker, final Logger logger, final Level level, final String format,
                              final Object[] params, final Throwable thrown) {
        if (format == null || marker == REDACTED || !level.isGreaterOrEqual(Level.WARN) || !LOGGERS.contains(logger.getName())) {
            return FilterReply.NEUTRAL;
        }
        logger.log(REDACTED, FQCN, Level.toLocationAwareLoggerInteger(level), "[ResourceLogRedactor] " + describe(format), null, null);
        return FilterReply.DENY;
    }

    private static String describe(final String message) {
        Matcher rejected = REJECTED.matcher(message);
        if (rejected.find()) {
            return "자원 처리 경고 path=" + GlobalExceptionHandler.redactPath(rejected.group(2)) + " reason=" + rejected.group(1);
        }
        Matcher outside = OUTSIDE.matcher(message);
        if (outside.find()) {
            return "자원 처리 경고 path=" + GlobalExceptionHandler.redactPath(outside.group(1)) + " reason=Resource outside allowed locations";
        }
        return "자원 처리 경고 reason=-";
    }
}
