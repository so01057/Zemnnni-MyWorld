package com.zemnnni.auth.global.validation;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatCode;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : InputTextTest
 * @작성일 : 2026-12-25
 * @설명 : 요청 글자 값의 길이·문자 검사(T-82a)
 */
class InputTextTest {

    private static void assertRejected(final Runnable call, final AuthErrorCode expected) {
        assertThatThrownBy(call::run)
                .isInstanceOf(ZemnnniException.class)
                .satisfies(e -> {
                    ZemnnniException ze = (ZemnnniException) e;
                    assertThat(ze.getErrorCode()).isEqualTo(expected);
                    assertThat(ze.getStatusCode().value()).isEqualTo(400);
                });
    }

    @Test
    @DisplayName("길이는 글자 수로 센다")
    void lengthCountsCharacters() {
        String emoji = new String(Character.toChars(0x1F600));

        assertThatCode(() -> InputText.check("가".repeat(50), "닉네임", 50)).doesNotThrowAnyException();
        assertThatCode(() -> InputText.check(emoji.repeat(50), "닉네임", 50)).doesNotThrowAnyException();
        assertRejected(() -> InputText.check("가".repeat(51), "닉네임", 50), AuthErrorCode.FIELD_TOO_LONG);
        assertRejected(() -> InputText.check(emoji.repeat(51), "닉네임", 50), AuthErrorCode.FIELD_TOO_LONG);
        assertThat(InputText.fits("a".repeat(50), 50)).isTrue();
        assertThat(InputText.fits("a".repeat(51), 50)).isFalse();
    }

    @Test
    @DisplayName("값이 없으면 검사하지 않는다")
    void nullIsNotChecked() {
        assertThatCode(() -> InputText.check(null, "닉네임", 50)).doesNotThrowAnyException();
        assertThatCode(() -> InputText.checkMultiline(null, "설명", 50)).doesNotThrowAnyException();
        assertThat(InputText.fits(null, 50)).isTrue();
    }

    @Test
    @DisplayName("제어 문자는 받지 않는다")
    void controlCharactersAreRejected() {
        for (String value : new String[] {"a\u0000", "\u0000", "a\u0001b", "a\tb", "a\nb", "a\rb", "a\u001fb", "a\u007f", "a\u0080", "a\u009f"}) {
            assertRejected(() -> InputText.check(value, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertThat(InputText.fits(value, 50)).isFalse();
        }
        assertThatCode(() -> InputText.check("홍길동 hong-1_2.3@", "닉네임", 50)).doesNotThrowAnyException();
    }

    @Test
    @DisplayName("화면에 보이는 값은 보이지 않는 문자와 짝 없는 surrogate도 받지 않는다")
    void visibleValuesRejectInvisibleCharacters() {
        int[] invisible = {0x200B, 0x2060, 0xFEFF, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E,
                0x2066, 0x2067, 0x2068, 0x2069, 0x2028, 0x2029, 0xD83D, 0xDE00};
        for (int code : invisible) {
            String value = "t82" + (char) code + "user";
            assertRejected(() -> InputText.checkVisible(value, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> InputText.checkVisibleMultiline(value, "설명", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertRejected(() -> InputText.checkIdentifier(value, "아이디", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
            assertThatCode(() -> InputText.check(value, "비밀번호", 50)).doesNotThrowAnyException();
        }
        String emoji = new String(Character.toChars(0x1F600));
        assertRejected(() -> InputText.checkVisible("t82" + (char) 0xD83D, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkVisible((char) 0xDE00 + emoji, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkVisible("t82\u0000", "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkVisible("가".repeat(51), "닉네임", 50), AuthErrorCode.FIELD_TOO_LONG);
        assertThatCode(() -> InputText.checkVisible("홍길동 " + emoji + " hong-1_2.3@", "닉네임", 50)).doesNotThrowAnyException();
        assertThatCode(() -> InputText.checkVisibleMultiline("첫 줄\r\n둘째 줄\t끝 " + emoji, "설명", 50)).doesNotThrowAnyException();
        assertThatCode(() -> InputText.checkVisible(null, "닉네임", 50)).doesNotThrowAnyException();
    }

    @Test
    @DisplayName("U+200C와 U+200D는 자유 글자 값에서는 받고 아이디 성격의 값에서는 받지 않는다")
    void joinersAreAcceptedOnlyInFreeText() {
        String family = new String(Character.toChars(0x1F468)) + (char) 0x200D + new String(Character.toChars(0x1F469))
                + (char) 0x200D + new String(Character.toChars(0x1F467));
        String persian = "می" + (char) 0x200C + "خواهم";

        for (String value : new String[] {family, "닉네임 " + family, persian}) {
            assertThatCode(() -> InputText.checkVisible(value, "닉네임", 50)).doesNotThrowAnyException();
            assertThatCode(() -> InputText.checkVisibleMultiline(value + "\n" + value, "설명", 50)).doesNotThrowAnyException();
            assertRejected(() -> InputText.checkIdentifier(value, "아이디", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        assertRejected(() -> InputText.checkVisible(family + (char) 0x200B, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkVisible(family + (char) 0x202E, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkVisible(family + (char) 0xD83D, "닉네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkIdentifier("가".repeat(51), "아이디", 50), AuthErrorCode.FIELD_TOO_LONG);
        assertRejected(() -> InputText.checkIdentifier("t82\nuser", "아이디", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertThatCode(() -> InputText.checkIdentifier("t82-user_1.2@", "아이디", 50)).doesNotThrowAnyException();
        assertThatCode(() -> InputText.checkIdentifier(null, "아이디", 50)).doesNotThrowAnyException();
    }

    @Test
    @DisplayName("여러 줄 값은 줄바꿈과 탭만 더 받는다")
    void multilineAcceptsLineBreaks() {
        assertThatCode(() -> InputText.checkMultiline("첫 줄\r\n둘째 줄\t끝", "설명", 50)).doesNotThrowAnyException();
        assertRejected(() -> InputText.checkMultiline("첫 줄\u0000", "설명", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkMultiline("첫 줄\u000b", "설명", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkMultiline("가".repeat(51), "설명", 50), AuthErrorCode.FIELD_TOO_LONG);
    }

    private static String of(final int... codePoints) {
        return new String(codePoints, 0, codePoints.length);
    }

    @Test
    @DisplayName("보이는 글자가 하나도 없는 닉네임은 빈 값으로 다룬다")
    void nicknameWithoutVisibleCharacterIsBlank() {
        int[] blank = {0x20, 0xA0, 0x3000, 0x3164, 0x115F, 0x1160, 0xFFA0, 0x00AD, 0x2061, 0x2064, 0x034F, 0x180E, 0x206A, 0x206F,
                0xE0001, 0xE0041, 0xE007F, 0x200B, 0x200D, 0xFE0F, 0xE0100, 0x2800};
        for (int code : blank) {
            for (String value : new String[] {of(code), of(code, code), of(0x20, code, 0x3164)}) {
                assertRejected(() -> InputText.nickname(value, 50), AuthErrorCode.NICKNAME_REQUIRED);
            }
        }
        assertRejected(() -> InputText.nickname(null, 50), AuthErrorCode.NICKNAME_REQUIRED);
        assertRejected(() -> InputText.nickname("", 50), AuthErrorCode.NICKNAME_REQUIRED);
    }

    @Test
    @DisplayName("채움 문자와 서식 문자는 닉네임에 섞여 있어도 받지 않고, 변형 선택자와 U+034F는 받는다")
    void nicknameRejectsMixedFillers() {
        int[] rejected = {0x3164, 0x115F, 0x1160, 0xFFA0, 0x00AD, 0x2061, 0x2062, 0x2063, 0x2064, 0x180E,
                0x206A, 0x206B, 0x206C, 0x206D, 0x206E, 0x206F, 0xE0001, 0xE0020, 0xE007F, 0x200B, 0x202E, 0x0000};
        for (int code : rejected) {
            assertRejected(() -> InputText.nickname("닉" + of(code) + "네임", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        }
        String heart = of(0x2764, 0xFE0F);
        String variant = of(0x845B, 0xE0100);
        for (String value : new String[] {"홍길동", "hong 1", heart, variant, "a" + of(0x034F) + "b", "가" + of(0x200D) + "나"}) {
            assertThat(InputText.nickname(value, 50)).isEqualTo(value);
        }
    }

    @Test
    @DisplayName("닉네임은 NFC로 맞춘 값을 돌려주고 길이도 그 값으로 센다")
    void nicknameIsNormalized() {
        String decomposed = java.text.Normalizer.normalize("각".repeat(50), java.text.Normalizer.Form.NFD);

        assertThat(decomposed).hasSize(150);
        assertThat(InputText.nickname(decomposed, 50)).isEqualTo("각".repeat(50));
        assertRejected(() -> InputText.nickname("가".repeat(51), 50), AuthErrorCode.FIELD_TOO_LONG);
    }
}
