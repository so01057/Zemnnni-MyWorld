package com.zemnnni.invest.global.integration.toss;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.time.Instant;

import static org.assertj.core.api.Assertions.assertThat;

/**
 * @작성자 : zemnnni
 * @파일명 : TossInvestClientParsingTest
 * @작성일 : 2026-10-24
 * @설명 : 토스 응답 시각 문자열(오프셋 포함·UTC·오프셋 없는 한국 시각·밀리초)을 같은 순간으로 해석하는지 검증 (B-1 ④)
 */
class TossInvestClientParsingTest {

    private static final Instant KST_10AM = Instant.parse("2026-10-24T01:00:00Z");

    @Test
    @DisplayName("오프셋 포함, UTC(Z), 오프셋 없는 한국 시각은 모두 같은 순간이다")
    void parsesAllFormatsToSameInstant() {
        assertThat(TossInvestClient.parseTossInstant("2026-10-24T10:00:00+09:00")).isEqualTo(KST_10AM);
        assertThat(TossInvestClient.parseTossInstant("2026-10-24T01:00:00Z")).isEqualTo(KST_10AM);
        assertThat(TossInvestClient.parseTossInstant("2026-10-24T10:00:00")).isEqualTo(KST_10AM);
    }

    @Test
    @DisplayName("오프셋 없는 시각의 밀리초는 버리고 초 단위로 해석한다")
    void dropsFractionWithoutOffset() {
        assertThat(TossInvestClient.parseTossInstant("2026-10-24T10:00:00.123")).isEqualTo(KST_10AM);
    }

    @Test
    @DisplayName("비었거나 해석할 수 없으면 null")
    void invalidIsNull() {
        assertThat(TossInvestClient.parseTossInstant(null)).isNull();
        assertThat(TossInvestClient.parseTossInstant(" ")).isNull();
        assertThat(TossInvestClient.parseTossInstant("어제 오후")).isNull();
    }
}
