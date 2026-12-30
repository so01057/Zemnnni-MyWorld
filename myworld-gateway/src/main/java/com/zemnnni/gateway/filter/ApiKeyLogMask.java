package com.zemnnni.gateway.filter;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.turbo.TurboFilter;
import ch.qos.logback.core.spi.FilterReply;
import org.slf4j.Marker;
import org.slf4j.helpers.MessageFormatter;

import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyLogMask
 * @작성일 : 2026-12-31
 * @설명 : 개인 API 키를 로그에 남기지 않는다. 로거와 수준을 가리지 않고, 찍힐 줄에 키 모양(mwk_)이 있으면 앞 8자 뒤를 가린 줄로 바꿔
 *        같은 로거에 같은 수준으로 남긴다. 그런 줄의 예외는 종류와 스택 프레임만 적는다(예외 문구에 키가 있을 수 있다).
 */
class ApiKeyLogMask extends TurboFilter {

    private static final String FQCN = Logger.class.getName();
    private static final int MAX_CAUSES = 20;

    /* 모양이 깨진 키도 가리게, 구분 글자가 나올 때까지를 키로 본다. 이미 가린 줄은 다시 맞지 않는다({ 에서 멈춘다) */
    private static final Pattern KEY = Pattern.compile("(mwk(?:_|%(?:25)*5[fF])[0-9A-Za-z]{0,4}+)[^\\s/?&;#\"'<>(),\\[\\]{}]+");

    @Override
    public FilterReply decide(final Marker marker, final Logger logger, final Level level, final String format,
                              final Object[] params, final Throwable thrown) {
        if (format == null || !level.isGreaterOrEqual(logger.getEffectiveLevel())) {
            return FilterReply.NEUTRAL;
        }
        String message = params == null ? format : MessageFormatter.arrayFormat(format, params).getMessage();
        Throwable cause = thrown == null && params != null ? MessageFormatter.getThrowableCandidate(params) : thrown;
        if (!KEY.matcher(message).find() && !mentionsKey(cause)) {
            return FilterReply.NEUTRAL;
        }
        String trace = cause == null ? "" : " trace=" + GatewayErrorHandler.describe(cause);
        logger.log(marker, FQCN, Level.toLocationAwareLoggerInteger(level), mask(message) + trace, null, null);
        return FilterReply.DENY;
    }

    static String mask(final String text) {
        return KEY.matcher(text).replaceAll("$1" + GatewayLogPaths.REDACTED);
    }

    private static boolean mentionsKey(final Throwable thrown) {
        Throwable current = thrown;
        for (int depth = 0; current != null && depth < MAX_CAUSES; depth++) {
            if (KEY.matcher(String.valueOf(current)).find()) {
                return true;
            }
            for (Throwable suppressed : current.getSuppressed()) {
                if (KEY.matcher(String.valueOf(suppressed)).find()) {
                    return true;
                }
            }
            current = current.getCause();
        }
        return false;
    }
}
