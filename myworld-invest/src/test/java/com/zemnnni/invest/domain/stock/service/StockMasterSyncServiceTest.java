package com.zemnnni.invest.domain.stock.service;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : StockMasterSyncServiceTest
 * @작성일 : 2026-10-24
 * @설명 : 국내 종목명으로 ETF 여부를 판별할 때 운용사 브랜드 ETF는 ETF로, 브랜드 단어로 시작하는 일반 종목은 주식으로 보는지 검증 (B-1 ④)
 */
class StockMasterSyncServiceTest {

    @ParameterizedTest
    @ValueSource(strings = {"KODEX 200", "TIGER 미국S&P500", "ACE 미국나스닥100", "SOL 미국배당다우존스", "파워 코스피100", "히어로즈 TDF2050액티브"})
    @DisplayName("운용사 브랜드로 시작하는 ETF 이름은 ETF다")
    void etfNames(final String name) {
        assertThat(StockMasterSyncService.isKrEtfName(name)).isTrue();
    }

    @ParameterizedTest
    @ValueSource(strings = {"삼성전자", "파워로직스", "파워넷", "마이티안전", "히어로즈캐피탈"})
    @DisplayName("한글 브랜드 단어로 시작해도 공백 없이 이어진 일반 종목은 ETF가 아니다")
    void stockNames(final String name) {
        assertThat(StockMasterSyncService.isKrEtfName(name)).isFalse();
    }
}
