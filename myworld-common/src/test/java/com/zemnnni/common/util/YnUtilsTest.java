/**
 * @작성자 : jaemin.shin
 * @파일명 : YnUtilsTest
 * @작성일 : 2026-06-02
 * @설명 : Boolean 배제 VARCHAR(1) 'Y'/'N' 매핑 유틸리티 YnUtils에 대한 JUnit 5 자가 검증 단위 테스트 클래스
 */
package com.zemnnni.common.util;

import org.junit.jupiter.api.DisplayName;

import static org.assertj.core.api.Assertions.assertThat;
import org.junit.jupiter.api.Test;


class YnUtilsTest {

    @Test
    @DisplayName("문자열 대문자 Y 판단 검증 - Y 또는 공백 포함 Y일 때 true를 반환한다")
    void isY_Success() {
        /* given & when & then */
        assertThat(YnUtils.isY("Y")).isTrue();
        assertThat(YnUtils.isY(" Y ")).isTrue();
        assertThat(YnUtils.isY("N")).isFalse();
        assertThat(YnUtils.isY("y")).isFalse(); /* 대소문자 엄격 판단 */
        assertThat(YnUtils.isY(null)).isFalse();
        assertThat(YnUtils.isY("")).isFalse();
        assertThat(YnUtils.isY("   ")).isFalse();
    }

    @Test
    @DisplayName("문자열 대문자 N 판단 검증 - N 또는 공백 포함 N일 때 true를 반환한다")
    void isN_Success() {
        /* given & when & then */
        assertThat(YnUtils.isN("N")).isTrue();
        assertThat(YnUtils.isN(" N ")).isTrue();
        assertThat(YnUtils.isN("Y")).isFalse();
        assertThat(YnUtils.isN("n")).isFalse(); /* 대소문자 엄격 판단 */
        assertThat(YnUtils.isN(null)).isFalse();
        assertThat(YnUtils.isN("")).isFalse();
        assertThat(YnUtils.isN("   ")).isFalse();
    }

    @Test
    @DisplayName("boolean 기본 타입을 전사 표준 Y/N 문자열로 변환하는 기능을 테스트한다")
    void toYn_Success() {
        /* given & when & then */
        assertThat(YnUtils.toYn(true)).isEqualTo("Y");
        assertThat(YnUtils.toYn(false)).isEqualTo("N");
    }

    @Test
    @DisplayName("Boolean 래퍼 객체를 Y/N 문자열로 Null-Safe하게 변환하는 기능을 테스트한다")
    void toYnSafe_Success() {
        /* given & when & then */
        assertThat(YnUtils.toYnSafe(Boolean.TRUE)).isEqualTo("Y");
        assertThat(YnUtils.toYnSafe(Boolean.FALSE)).isEqualTo("N");
        assertThat(YnUtils.toYnSafe(null)).isEqualTo("N"); /* null 안전 검증 */
    }
}
