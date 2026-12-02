/**
 * @작성자 : jaemin.shin
 * @파일명 : UlidUtilsTest
 * @작성일 : 2026-06-02
 * @설명 : 26자리 소문자 글로벌 PK ULID 식별자 유효성 검증 유틸리티 UlidUtils에 대한 JUnit 5 단위 테스트 클래스
 */
package com.zemnnni.common.util;

import org.junit.jupiter.api.DisplayName;

import static org.assertj.core.api.Assertions.assertThat;
import org.junit.jupiter.api.Test;


class UlidUtilsTest {

    @Test
    @DisplayName("26자리 소문자 ULID 포맷이 들어왔을 때 정상적으로 유효하다고 판단하는지 테스트한다")
    void isValidUlid_Success() {
        /* given */
        String validUlid = "01hqp15abcde1234567890efgh";

        /* when & then */
        assertThat(UlidUtils.isValidUlid(validUlid)).isTrue();
        assertThat(UlidUtils.isValidUlid("  01hqp15abcde1234567890efgh  ")).isTrue(); /* 공백 트림 처리 검증 */
    }

    @Test
    @DisplayName("비정상적인 길이, 대문자 함유, Null 혹은 공백일 때 유효하지 않다고 필터링하는지 테스트한다")
    void isValidUlid_Failure() {
        /* given & when & then */
        assertThat(UlidUtils.isValidUlid("01HQP15ABCDE1234567890EFGH")).isFalse(); /* 대문자 함유 불통과 정책 */
        assertThat(UlidUtils.isValidUlid("01hqp15abcde1234")).isFalse(); /* 짧은 길이 불통과 */
        assertThat(UlidUtils.isValidUlid("01hqp15abcde1234567890efgh123")).isFalse(); /* 긴 길이 불통과 */
        assertThat(UlidUtils.isValidUlid(null)).isFalse(); /* Null 안전 검증 */
        assertThat(UlidUtils.isValidUlid("")).isFalse(); /* 공백 문자열 */
        assertThat(UlidUtils.isValidUlid("   ")).isFalse(); /* 스페이스 */
    }

    @Test
    @DisplayName("ULID 검증 결과에 따라 정상 값 혹은 지정된 대체 기본값을 반환하는 기능을 테스트한다")
    void getValidOrDefault_Success() {
        /* given */
        String validUlid = "01hqp15abcde1234567890efgh";
        String defaultUlid = "00000000000000000000000000";

        /* when & then */
        assertThat(UlidUtils.getValidOrDefault(validUlid, defaultUlid)).isEqualTo(validUlid);
        assertThat(UlidUtils.getValidOrDefault("invalid-ulid", defaultUlid)).isEqualTo(defaultUlid);
        assertThat(UlidUtils.getValidOrDefault(null, defaultUlid)).isEqualTo(defaultUlid);
    }
}
