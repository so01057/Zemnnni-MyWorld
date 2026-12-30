package com.zemnnni.auth.domain.apikey.support;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.util.Arrays;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyGeneratorTest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 원문의 모양(T-159a). 원문은 시험 출력에 남기지 않는다
 */
class ApiKeyGeneratorTest {

    private static String base62(final int value) {
        byte[] bytes = new byte[32];
        bytes[31] = (byte) value;
        return ApiKeyGenerator.base62(bytes);
    }

    @Test
    @DisplayName("작은 수는 앞을 0으로 채우고, 가장 큰 수도 43자 안에 든다")
    void base62HasFixedLength() {
        assertThat(base62(0)).isEqualTo("0".repeat(43));
        assertThat(base62(9)).isEqualTo("0".repeat(42) + "9");
        assertThat(base62(10)).isEqualTo("0".repeat(42) + "A");
        assertThat(base62(36)).isEqualTo("0".repeat(42) + "a");
        assertThat(base62(61)).isEqualTo("0".repeat(42) + "z");
        assertThat(base62(62)).isEqualTo("0".repeat(41) + "10");
        byte[] largest = new byte[32];
        Arrays.fill(largest, (byte) 0xFF);
        assertThat(ApiKeyGenerator.base62(largest)).hasSize(43).doesNotStartWith("0");
    }

    @Test
    @DisplayName("만들 때마다 다르다")
    void rawKeysDiffer() {
        assertThat(ApiKeyGenerator.newRawKey().equals(ApiKeyGenerator.newRawKey())).isFalse();
    }
}
