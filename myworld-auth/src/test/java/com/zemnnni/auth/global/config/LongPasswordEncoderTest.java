package com.zemnnni.auth.global.config;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : LongPasswordEncoderTest
 * @작성일 : 2026-12-29
 * @설명 : 가입에서 받는 길이의 비밀번호를 모두 저장하고 다시 견줄 수 있는지 검증. 값은 모두 지어낸 것이다
 */
class LongPasswordEncoderTest {

    /* 운영이 쓰는 빈 그대로 */
    private final PasswordEncoder encoder = new SecurityConfig(null, null, null, null, "").passwordEncoder();

    @ParameterizedTest
    @ValueSource(ints = {1, 24, 25, 72, 73, 200})
    @DisplayName("영문이든 한글이든 200자까지 저장하고, 기본 인코더로 견줘도 맞는다")
    void storesPasswordsUpTo200Characters(final int length) {
        for (String letter : new String[]{"p", "가"}) {
            String password = letter.repeat(length);

            String stored = encoder.encode(password);

            assertThat(stored).startsWith("{bcrypt}$2a$10$");
            assertThat(encoder.matches(password, stored)).isTrue();
            assertThat(PasswordEncoderFactories.createDelegatingPasswordEncoder().matches(password, stored)).isTrue();
            assertThat(encoder.matches("x" + password, stored)).isFalse();
            assertThat(encoder.upgradeEncoding(stored)).isFalse();
        }
    }

    @Test
    @DisplayName("72바이트 자리에서 한글 한 글자가 나뉘어도 맞는다")
    void splitsInsideCharacter() {
        String password = "p" + "가".repeat(30);

        assertThat(encoder.matches(password, encoder.encode(password))).isTrue();
    }
}
