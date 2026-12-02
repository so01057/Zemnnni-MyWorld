package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.NullAndEmptySource;
import org.junit.jupiter.params.provider.ValueSource;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : NotifyTimeFormatTest
 * @작성일 : 2026-12-02
 * @설명 : 알림 시각을 스케줄러가 찾는 HH:mm으로 맞추고 잘못된 값은 거부하는지 검증 (DM-1)
 */
class NotifyTimeFormatTest {

    @ParameterizedTest
    @CsvSource({"09:00,09:00", "9:00,09:00", " 7:05 ,07:05", "00:00,00:00", "23:59,23:59"})
    @DisplayName("한 자리 시와 공백을 HH:mm으로 맞춘다")
    void normalizes(final String raw, final String expected) {
        assertThat(NotificationSettingService.normalizeNotifyTime(raw)).isEqualTo(expected);
    }

    @ParameterizedTest
    @NullAndEmptySource
    @ValueSource(strings = {"24:00", "12:60", "9", "09:5", "0900", "ab:cd", "123:00"})
    @DisplayName("형식이나 범위가 틀리면 INV010으로 거부한다")
    void rejects(final String raw) {
        assertThatThrownBy(() -> NotificationSettingService.normalizeNotifyTime(raw))
                .isInstanceOf(ZemnnniException.class)
                .hasMessageContaining("INV010");
    }
}
