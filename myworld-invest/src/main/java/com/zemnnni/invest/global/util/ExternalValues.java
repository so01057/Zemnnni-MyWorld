package com.zemnnni.invest.global.util;

import java.math.BigDecimal;

/**
 * @작성자 : zemnnni
 * @파일명 : ExternalValues
 * @작성일 : 2026-10-28
 * @설명 : 외부 응답(증권사 API JSON, 거래소 종목 파일, 검색 엔진 결과)의 느슨한 값을 자바 값으로 바꾼다.
 *        값이 없거나 형식이 맞지 않으면 빈 문자열·0으로 대체한다(화면에 0으로 표시되는 것이 원래 동작).
 *        증권사별로 다른 형식(키움의 부호·0 채움 숫자 등)은 각 클라이언트가 따로 처리한다.
 */
public final class ExternalValues {

    private ExternalValues() {
    }

    /* null이면 "", 앞뒤 공백 제거 */
    public static String text(final Object value) {
        return value == null ? "" : value.toString().trim();
    }

    /* 천 단위 쉼표 허용("1,234"), 비었거나 숫자가 아니면 0 */
    public static long toLong(final Object value) {
        String text = numeric(value);
        if (text.isEmpty()) {
            return 0L;
        }
        try {
            return Long.parseLong(text);
        } catch (NumberFormatException e) {
            /* 외부 응답의 숫자 칸에 문자가 섞인 경우 — 0으로 대체(기존 동작) */
            return 0L;
        }
    }

    /* 천 단위 쉼표 허용, 비었거나 숫자가 아니면 0 */
    public static BigDecimal toBigDecimal(final Object value) {
        String text = numeric(value);
        if (text.isEmpty()) {
            return BigDecimal.ZERO;
        }
        try {
            return new BigDecimal(text);
        } catch (NumberFormatException e) {
            /* 외부 응답의 숫자 칸에 문자가 섞인 경우 — 0으로 대체(기존 동작) */
            return BigDecimal.ZERO;
        }
    }

    private static String numeric(final Object value) {
        return text(value).replace(",", "");
    }
}
