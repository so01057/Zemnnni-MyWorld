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
    @DisplayName("여러 줄 값은 줄바꿈과 탭만 더 받는다")
    void multilineAcceptsLineBreaks() {
        assertThatCode(() -> InputText.checkMultiline("첫 줄\r\n둘째 줄\t끝", "설명", 50)).doesNotThrowAnyException();
        assertRejected(() -> InputText.checkMultiline("첫 줄\u0000", "설명", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkMultiline("첫 줄\u000b", "설명", 50), AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        assertRejected(() -> InputText.checkMultiline("가".repeat(51), "설명", 50), AuthErrorCode.FIELD_TOO_LONG);
    }
}
