/**
 * @작성자 : zemnnni
 * @파일명 : InputText
 * @작성일 : 2026-12-25
 * @설명 : 요청으로 받은 글자 값의 길이와 문자 검사(T-82a). 길이는 글자(코드 포인트) 수로 센다.
 *        값이 없으면(null) 검사하지 않는다. 필수 여부는 부르는 쪽이 따로 본다.
 *        화면에 보이는 값의 새 입력은 보이지 않는 문자도 받지 않는다:
 *        0폭 문자(U+200B, U+2060, U+FEFF), 방향 제어 문자(U+200E, U+200F, U+202A~U+202E, U+2066~U+2069),
 *        U+2028, U+2029, 짝 없는 surrogate. 비밀번호에는 쓰지 않는다.
 *        U+200C와 U+200D는 자유 글자 값(닉네임, 이름, 설명 등, checkVisible)에서는 받고
 *        아이디 성격의 값(checkIdentifier)에서는 받지 않는다.
 */
package com.zemnnni.auth.global.validation;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;

public final class InputText {

    private InputText() {
    }

    /* 한 줄 값: 길이 안이고 제어 문자가 없는지 */
    public static boolean fits(final String value, final int maxLength) {
        return value == null || (withinLength(value, maxLength) && !hasControlCharacter(value, false));
    }

    /* 한 줄 값 검사. 맞지 않으면 400 */
    public static void check(final String value, final String field, final int maxLength) {
        check(value, field, maxLength, false);
    }

    /* 여러 줄 값 검사. 줄바꿈과 탭은 받는다 */
    public static void checkMultiline(final String value, final String field, final int maxLength) {
        check(value, field, maxLength, true);
    }

    /* 화면에 보이는 한 줄 자유 글자 값 검사. 보이지 않는 문자도 받지 않되 U+200C, U+200D는 받는다 */
    public static void checkVisible(final String value, final String field, final int maxLength) {
        check(value, field, maxLength, false, Invisible.EXCEPT_JOINERS);
    }

    /* 화면에 보이는 여러 줄 자유 글자 값 검사 */
    public static void checkVisibleMultiline(final String value, final String field, final int maxLength) {
        check(value, field, maxLength, true, Invisible.EXCEPT_JOINERS);
    }

    /* 아이디 성격의 한 줄 값 검사. 보이지 않는 문자를 U+200C, U+200D까지 모두 받지 않는다 */
    public static void checkIdentifier(final String value, final String field, final int maxLength) {
        check(value, field, maxLength, false, Invisible.ALL);
    }

    /* 길이만 본다 */
    public static boolean withinLength(final String value, final int maxLength) {
        return value.length() <= maxLength || value.codePointCount(0, value.length()) <= maxLength;
    }

    private static void check(final String value, final String field, final int maxLength, final boolean multiline) {
        check(value, field, maxLength, multiline, Invisible.NONE);
    }

    private static void check(final String value, final String field, final int maxLength, final boolean multiline,
                              final Invisible rejected) {
        if (value == null) {
            return;
        }
        if (hasControlCharacter(value, multiline) || (rejected != Invisible.NONE && hasInvisibleCharacter(value, rejected == Invisible.ALL))) {
            throw new ZemnnniException(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED, field);
        }
        if (!withinLength(value, maxLength)) {
            throw new ZemnnniException(AuthErrorCode.FIELD_TOO_LONG, field, maxLength);
        }
    }

    private static boolean hasInvisibleCharacter(final String value, final boolean joinersToo) {
        for (int i = 0; i < value.length(); i++) {
            final char c = value.charAt(i);
            if (Character.isHighSurrogate(c)) {
                if (i + 1 >= value.length() || !Character.isLowSurrogate(value.charAt(i + 1))) {
                    return true;
                }
                i++;
                continue;
            }
            if (Character.isLowSurrogate(c) || isInvisible(c) || (joinersToo && isJoiner(c))) {
                return true;
            }
        }
        return false;
    }

    private static boolean isInvisible(final char c) {
        return c == '\u200B'
                || c == '\u200E'
                || c == '\u200F'
                || (c >= '\u2028' && c <= '\u202E')
                || c == '\u2060'
                || (c >= '\u2066' && c <= '\u2069')
                || c == '\uFEFF';
    }

    private static boolean isJoiner(final char c) {
        return c == '\u200C' || c == '\u200D';
    }

    /* 보이지 않는 문자 가운데 받지 않을 범위 */
    private enum Invisible {
        NONE, EXCEPT_JOINERS, ALL
    }

    private static boolean hasControlCharacter(final String value, final boolean multiline) {
        for (int i = 0; i < value.length(); i++) {
            final char c = value.charAt(i);
            if (multiline && (c == '\n' || c == '\r' || c == '\t')) {
                continue;
            }
            if (Character.isISOControl(c)) {
                return true;
            }
        }
        return false;
    }
}
