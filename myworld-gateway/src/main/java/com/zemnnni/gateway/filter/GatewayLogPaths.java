package com.zemnnni.gateway.filter;

import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : GatewayLogPaths
 * @작성일 : 2026-12-25
 * @설명 : 게이트웨이가 로그에 남기는 주소를 만든다. 공통 오류 로그(myworld-common GlobalExceptionHandler.redactPath)와 같은 규칙이다:
 *        쿼리 문자열과 경로 매개변수(; 뒤)는 버리고, 영문·숫자·-·_(퍼센트 인코딩 포함)가 20자 이상 이어진 값이 든 경로 조각은
 *        {redacted}로 바꾼다. 디코드하지 않은 경로(raw path)를 넣는다.
 */
public final class GatewayLogPaths {

    static final String REDACTED = "{redacted}";

    private static final Pattern TOKEN_LIKE = Pattern.compile("(?:[A-Za-z0-9_-]|%[0-9A-Fa-f]{2}){20,}+");

    private GatewayLogPaths() {
    }

    public static String redact(final String uri) {
        if (uri == null || uri.isEmpty()) {
            return "";
        }
        String path = uri;
        int end = indexOfAny(path, '?', '#');
        if (end >= 0) {
            path = path.substring(0, end);
        }
        String[] segments = path.split("/", -1);
        StringBuilder redacted = new StringBuilder(path.length());
        for (int i = 0; i < segments.length; i++) {
            if (i > 0) {
                redacted.append('/');
            }
            String segment = segments[i];
            int parameters = segment.indexOf(';');
            if (parameters >= 0) {
                segment = segment.substring(0, parameters);
            }
            redacted.append(TOKEN_LIKE.matcher(segment).find() ? REDACTED : segment);
        }
        return redacted.toString();
    }

    private static int indexOfAny(final String value, final char first, final char second) {
        for (int i = 0; i < value.length(); i++) {
            char current = value.charAt(i);
            if (current == first || current == second) {
                return i;
            }
        }
        return -1;
    }
}
