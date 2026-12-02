package com.zemnnni.invest.global.util;

import com.zemnnni.invest.domain.stock.support.StockCodes;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.math.BigDecimal;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : ExternalValuesTest
 * @작성일 : 2026-10-28
 * @설명 : 증권사·거래소·검색 응답의 느슨한 값 변환(공백·쉼표·빈 값·잘못된 숫자)과 종목 코드 국가 판별 (U-1)
 */
class ExternalValuesTest {

    @Test
    @DisplayName("문자열: null은 빈 문자열, 앞뒤 공백 제거")
    void text() {
        assertThat(ExternalValues.text(null)).isEmpty();
        assertThat(ExternalValues.text("  삼성전자 ")).isEqualTo("삼성전자");
        assertThat(ExternalValues.text(12)).isEqualTo("12");
    }

    @Test
    @DisplayName("숫자: 천 단위 쉼표 허용, 비었거나 숫자가 아니면 0")
    void numbers() {
        assertThat(ExternalValues.toLong("1,234")).isEqualTo(1234L);
        assertThat(ExternalValues.toLong(" ")).isZero();
        assertThat(ExternalValues.toLong("N/A")).isZero();
        assertThat(ExternalValues.toBigDecimal("12,345.67")).isEqualByComparingTo("12345.67");
        assertThat(ExternalValues.toBigDecimal(null)).isEqualByComparingTo(BigDecimal.ZERO);
        assertThat(ExternalValues.toBigDecimal("-")).isEqualByComparingTo(BigDecimal.ZERO);
    }

    @Test
    @DisplayName("종목 코드가 숫자 6자리면 KR, 영문 티커면 US")
    void countryOfStockCode() {
        assertThat(StockCodes.countryOf("005930")).isEqualTo("KR");
        assertThat(StockCodes.countryOf("AAPL")).isEqualTo("US");
        assertThat(StockCodes.countryOf(null)).isEqualTo("US");
    }
}
