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
 *        새로 만드는 아이디(newLoginId)는 영문 소문자, 숫자, _ . - 만 받고 대문자는 소문자로 바꿔 받는다(T-95a).
 *        사람이 적은 닉네임(nickname)은 NFC로 맞춘 값으로 보고, 보이는 글자가 하나도 없으면 빈 값으로 다룬다(T-89).
 */
package com.zemnnni.auth.global.validation;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;

import java.text.Normalizer;
import java.util.Locale;
import java.util.regex.Pattern;

public final class InputText {

    private static final Pattern LOGIN_ID_CHARACTERS = Pattern.compile("[a-z0-9_.-]+");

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

    /* 새로 만드는 아이디를 검사하고 저장할 값(소문자)을 돌려준다. 앞뒤 빈칸은 떼지 않고 거절한다.
       이미 저장된 아이디와 로그인에는 쓰지 않는다 */
    public static String newLoginId(final String value, final int minLength, final int maxLength) {
        final String lowered = lowerCaseAscii(value);
        if (!LOGIN_ID_CHARACTERS.matcher(lowered).matches()) {
            throw new ZemnnniException(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED, "아이디");
        }
        if (lowered.length() > maxLength) {
            throw new ZemnnniException(AuthErrorCode.FIELD_TOO_LONG, "아이디", maxLength);
        }
        if (lowered.length() < minLength) {
            throw new ZemnnniException(AuthErrorCode.FIELD_TOO_SHORT, "아이디", minLength);
        }
        return lowered;
    }

    /* ASCII로만 된 값을 소문자로 바꾼다. 다른 문자가 섞인 값은 그대로 돌려준다(다른 문자 체계의 글자가 영문으로 바뀌지 않게) */
    public static String lowerCaseAscii(final String value) {
        return value.chars().allMatch(c -> c < 0x80) ? value.toLowerCase(Locale.ROOT) : value;
    }

    /* 사람이 적은 닉네임을 검사하고 저장할 값(NFC)을 돌려준다. 보이는 글자가 없으면 닉네임이 없는 것과 같다 */
    public static String nickname(final String value, final int maxLength) {
        if (value == null || value.codePoints().allMatch(InputText::looksBlank)) {
            throw new ZemnnniException(AuthErrorCode.NICKNAME_REQUIRED);
        }
        final String normalized = Normalizer.normalize(value, Normalizer.Form.NFC);
        if (normalized.codePoints().anyMatch(InputText::isFillerOrFormat)) {
            throw new ZemnnniException(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED, "닉네임");
        }
        checkVisible(normalized, "닉네임", maxLength);
        return normalized;
    }

    /* 제어 문자를 뺀 값 */
    public static String withoutControlCharacters(final String value) {
        return value.codePoints().filter(c -> !Character.isISOControl(c))
                .collect(StringBuilder::new, StringBuilder::appendCodePoint, StringBuilder::append).toString();
    }

    public static boolean hasControlCharacter(final String value) {
        return hasControlCharacter(value, false);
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

    /* 화면에 아무것도 그리지 않는 문자. 이것만으로 된 닉네임은 빈 값이다 */
    private static boolean looksBlank(final int c) {
        return Character.isWhitespace(c) || Character.isSpaceChar(c) || isFillerOrFormat(c)
                || c == 0x2800
                || c == 0x034F
                || (Character.isBmpCodePoint(c) && (isInvisible((char) c) || isJoiner((char) c)))
                || (c >= 0x180B && c <= 0x180F)
                || (c >= 0xFE00 && c <= 0xFE0F)
                || (c >= 0xE0100 && c <= 0xE01EF);
    }

    /* 닉네임에 섞여 있어도 받지 않는 문자: 한글 채움 문자, U+00AD, U+180E, U+2061~U+2064, U+206A~U+206F, 태그 문자.
       변형 선택자와 U+034F는 섞여 있으면 받는다 */
    private static boolean isFillerOrFormat(final int c) {
        return c == 0x3164 || c == 0x115F || c == 0x1160 || c == 0xFFA0
                || c == 0x00AD
                || c == 0x180E
                || (c >= 0x2061 && c <= 0x2064)
                || (c >= 0x206A && c <= 0x206F)
                || (c >= 0xE0000 && c <= 0xE007F);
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
