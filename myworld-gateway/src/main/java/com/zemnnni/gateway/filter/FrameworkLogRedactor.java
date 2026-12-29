package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.turbo.TurboFilter;
import ch.qos.logback.core.spi.FilterReply;
import org.slf4j.Marker;
import org.slf4j.MarkerFactory;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : FrameworkLogRedactor
 * @작성일 : 2026-12-26
 * @설명 : 프레임워크가 요청의 주소나 헤더를 담아 남기는 WARN·ERROR 줄을, 그 값을 뺀 줄로 바꿔 같은 로거에 같은 수준으로 남긴다.
 *        정해 둔 로거(LOGGERS)만 다루고 나머지 로거와 DEBUG 이하는 그대로 둔다. 예외 객체는 넘기지 않고 종류와 스택 프레임만 적는다
 *        (예외 문구와 덧붙은 정보에 주소가 들어 있을 수 있다). 모양을 모르는 줄은 내용을 적지 않는다.
 */
class FrameworkLogRedactor extends TurboFilter {

    static final String SPRING_ERRORS = "org.springframework.web.server.adapter.HttpWebHandlerAdapter";
    static final String NETTY_REQUESTS = "reactor.netty.http.server.HttpServerOperations";
    static final String RESOURCE_PATHS = "org.springframework.web.reactive.resource.ResourceHandlerUtils";
    static final String RESOURCE_LOOKUP = "org.springframework.web.reactive.resource.PathResourceResolver";

    private static final String FQCN = Logger.class.getName();
    private static final Marker REDACTED = MarkerFactory.getMarker("GATEWAY_REDACTED");

    /* 예: [1a2b-3] Error [java.io.IOException: ...] for HTTP GET "/a?b=c", but ServerHttpResponse already committed (200 OK) */
    private static final Pattern SPRING_REQUEST = Pattern.compile("HTTP ([A-Za-z]{1,20}) \"([^\"]*)\"(?:, but [^\"]*\\((\\d{3})[^\"]*)?$");
    private static final Pattern SPRING_ERROR_KIND = Pattern.compile("^(?:\\[[^\\]]*] )?Error \\[([\\w.$]{1,200})");
    private static final Pattern DECODE_FAILURE_KIND = Pattern.compile("failure\\(((?:io\\.netty|java)\\.[\\w.$]{1,200}(?:Exception|Error))");
    /* 예: "Path with "WEB-INF" or "META-INF": [a/b]". Spring이 줄 전체를 따옴표로 감싼다 */
    private static final Pattern RESOURCE_REJECTED = Pattern.compile("^\"?(Path (?:with \"WEB-INF\" or \"META-INF\""
            + "|represents URL or has \"url:\" prefix|contains \"\\.\\./\" after call to StringUtils#cleanPath)): \\[(.*)]\"?$", Pattern.DOTALL);
    private static final Pattern RESOURCE_OUTSIDE = Pattern.compile("^\"?Resource path \"(.*?)\" was successfully resolved but resource ", Pattern.DOTALL);

    @Override
    public FilterReply decide(final Marker marker, final Logger logger, final Level level, final String format,
                              final Object[] params, final Throwable thrown) {
        if (format == null || marker == REDACTED || !level.isGreaterOrEqual(Level.WARN)) {
            return FilterReply.NEUTRAL;
        }
        String safe;
        if (SPRING_ERRORS.equals(logger.getName())) {
            safe = describeSpringError(format);
        } else if (NETTY_REQUESTS.equals(logger.getName())) {
            safe = describeNettyRequest(format, params);
        } else if (RESOURCE_PATHS.equals(logger.getName()) || RESOURCE_LOOKUP.equals(logger.getName())) {
            safe = describeResource(format);
        } else {
            return FilterReply.NEUTRAL;
        }
        String trace = thrown == null ? "" : " trace=" + GatewayErrorHandler.describe(thrown);
        logger.log(REDACTED, FQCN, Level.toLocationAwareLoggerInteger(level), "[FrameworkLogRedactor] " + safe + trace, null, null);
        return FilterReply.DENY;
    }

    private static String describeSpringError(final String message) {
        Matcher kind = SPRING_ERROR_KIND.matcher(message);
        String reason = kind.find() ? kind.group(1) : "-";
        Matcher request = SPRING_REQUEST.matcher(message);
        if (!request.find()) {
            return "요청 처리 오류 reason=" + reason;
        }
        return "요청 처리 오류 method=" + request.group(1) + " path=" + GatewayLogPaths.redact(request.group(2))
                + " committed=" + (request.group(3) == null ? "N" : request.group(3)) + " reason=" + reason;
    }

    private static String describeResource(final String message) {
        Matcher rejected = RESOURCE_REJECTED.matcher(message);
        if (rejected.find()) {
            return "자원 처리 경고 path=" + GatewayLogPaths.redact(rejected.group(2)) + " reason=" + rejected.group(1);
        }
        Matcher outside = RESOURCE_OUTSIDE.matcher(message);
        if (outside.find()) {
            return "자원 처리 경고 path=" + GatewayLogPaths.redact(outside.group(1)) + " reason=Resource outside allowed locations";
        }
        return "자원 처리 경고 reason=-";
    }

    /* 틀(format)은 연결 번호와 정해진 글뿐이라 남기고, 끼워 넣는 값(요청 원문)에서는 예외 종류만 꺼낸다 */
    private static String describeNettyRequest(final String format, final Object[] params) {
        StringBuilder safe = new StringBuilder(format.replace("{}", "(생략)"));
        if (params != null) {
            for (Object param : params) {
                Matcher kind = DECODE_FAILURE_KIND.matcher(String.valueOf(param));
                if (kind.find()) {
                    safe.append(" reason=").append(kind.group(1));
                }
            }
        }
        return safe.toString();
    }
}
