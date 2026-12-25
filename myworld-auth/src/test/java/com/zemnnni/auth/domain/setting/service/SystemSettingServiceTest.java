package com.zemnnni.auth.domain.setting.service;

import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.setting.entity.SystemSetting;
import com.zemnnni.auth.domain.setting.repository.SystemSettingRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;

import java.util.Optional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.BDDMockito.given;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;

/**
 * @작성자 : zemnnni
 * @파일명 : SystemSettingServiceTest
 * @작성일 : 2026-12-09
 * @설명 : 리프레시 토큰 만료일 설정은 토큰 절대 수명(90일)을 넘을 수 없다
 */
@ExtendWith(MockitoExtension.class)
class SystemSettingServiceTest {

    @Mock private SystemSettingRepository settingRepository;

    private SystemSettingService service;
    private SystemSetting expiry;

    @BeforeEach
    void setUp() {
        service = new SystemSettingService(settingRepository);
        expiry = SystemSetting.builder().settingKey(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS).settingValue("30").build();
        given(settingRepository.findById(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS)).willReturn(Optional.of(expiry));
    }

    @Test
    @DisplayName("만료일을 절대 수명보다 길게 저장하면 AUTH024, 값은 그대로")
    void expiryAboveAbsoluteMaxRejected() {
        final String tooLong = String.valueOf(RefreshTokenService.ABSOLUTE_MAX_DAYS + 1);

        assertThatThrownBy(() -> service.update(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, tooLong, "admin"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.SETTING_VALUE_OUT_OF_RANGE);
        assertThat(expiry.getSettingValue()).isEqualTo("30");
        verify(settingRepository, never()).saveAndFlush(any());
    }

    @Test
    @DisplayName("설정 값의 길이·문자 검사")
    void valueShape() {
        org.mockito.Mockito.reset(settingRepository);

        assertThatThrownBy(() -> service.update(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, "1".repeat(501), "admin"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_TOO_LONG);
        assertThatThrownBy(() -> service.update(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, "3\u00000", "admin"))
                .isInstanceOf(ZemnnniException.class)
                .extracting(e -> ((ZemnnniException) e).getErrorCode()).isEqualTo(AuthErrorCode.FIELD_CHARACTER_NOT_ALLOWED);
        org.mockito.Mockito.verifyNoInteractions(settingRepository);
    }

    @Test
    @DisplayName("절대 수명과 같은 값은 저장되고 바로 읽힌다")
    void expiryAtAbsoluteMaxSaved() {
        final String max = String.valueOf(RefreshTokenService.ABSOLUTE_MAX_DAYS);

        service.update(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, max, "admin");

        assertThat(service.getInt(SystemSettingService.REFRESH_TOKEN_EXPIRY_DAYS, 30)).isEqualTo(RefreshTokenService.ABSOLUTE_MAX_DAYS);
    }

    @Test
    @DisplayName("부팅 때 이미 있는 행의 설명이 코드와 다르면 코드 설명으로 맞춘다")
    void initSyncsDescription() {
        expiry.setDescription("옛 설명");

        service.init();

        assertThat(expiry.getDescription()).contains("최대 " + RefreshTokenService.ABSOLUTE_MAX_DAYS + "일");
        verify(settingRepository).save(expiry);
    }
}
