package com.zemnnni.common.trace;

import org.slf4j.MDC;

import java.util.UUID;
import java.util.regex.Pattern;

/**
 * @작성자 : zemnnni
 * @파일명 : TraceId
 * @작성일 : 2026-10-24
 * @설명 : 요청 추적 ID. 게이트웨이가 X-Trace-Id 헤더로 전파하고, 서비스는 TraceIdFilter가 MDC의 traceId로 넣어 로그와 에러 응답에 같은 값을 쓴다.
 */
public final class TraceId {

    public static final String HEADER = "X-Trace-Id";
    public static final String MDC_KEY = "traceId";

    /* 전달받은 ID는 영숫자·하이픈 64자 이하만 받는다(로그 주입 방지) */
    private static final Pattern VALID = Pattern.compile("[A-Za-z0-9-]{1,64}");

    private TraceId() {
    }

    /* 새 추적 ID(하이픈 없는 UUID 32자) */
    public static String generate() {
        return UUID.randomUUID().toString().replace("-", "");
    }

    /* 전달받은 ID가 형식에 맞으면 그대로, 없거나 이상하면 새로 만든다(서블릿·게이트웨이 필터 공용) */
    public static String acceptOrGenerate(final String incoming) {
        return (incoming != null && VALID.matcher(incoming).matches()) ? incoming : generate();
    }

    /* 현재 MDC의 추적 ID. 필터 밖이라 없으면 새로 만든다(MDC에는 넣지 않음 — 정리할 주체가 없으므로) */
    public static String current() {
        String traceId = MDC.get(MDC_KEY);
        return (traceId == null || traceId.isBlank()) ? generate() : traceId;
    }
}
