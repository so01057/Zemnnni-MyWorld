/**
 * @작성자 : zemnnni
 * @파일명 : InputText
 * @작성일 : 2026-12-25
 * @설명 : 요청으로 받은 글자 값의 길이와 문자 검사(T-82a). 길이는 글자(코드 포인트) 수로 센다.
 *        값이 없으면(null) 검사하지 않는다. 필수 여부는 부르는 쪽이 따로 본다.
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

    private static void check(final String value, final String field, final int maxLength, final boolean multiline) {
        if (value == null) {
            return;
        }
        if (hasControlCharacter(value, multiline)) {
            throw new ZemnnniException(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED, field);
        }
        if (!withinLength(value, maxLength)) {
            throw new ZemnnniException(AuthErrorCode.FIELD_TOO_LONG, field, maxLength);
        }
    }

    private static boolean withinLength(final String value, final int maxLength) {
        return value.length() <= maxLength || value.codePointCount(0, value.length()) <= maxLength;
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
