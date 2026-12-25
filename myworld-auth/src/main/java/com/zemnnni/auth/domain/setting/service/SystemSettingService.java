/**
 * @작성자 : jaemin.shin
 * @파일명 : SystemSettingService
 * @작성일 : 2026-07-31
 * @설명 : 재기동 없이 런타임에 값을 바꿀 수 있는 시스템 설정 관리. 부팅 시 알려진 키의 기본값을
 *         DB에 없으면 채워넣고, 이후 조회는 메모리 캐시로 처리 - 매 로그인/토큰 갱신마다 DB를
 *         타지 않도록. 관리자가 값을 바꾸면 캐시도 그 자리에서 즉시 갱신된다(단일 레플리카 전제 -
 *         myworld-auth를 여러 레플리카로 스케일하면 이 캐시가 인스턴스마다 따로 놀아 깨진다).
 */
package com.zemnnni.auth.domain.setting.service;

import com.zemnnni.auth.domain.auth.service.RefreshTokenService;
import com.zemnnni.auth.domain.setting.dto.SystemSettingResponse;
import com.zemnnni.auth.domain.setting.entity.SystemSetting;
import com.zemnnni.auth.domain.setting.repository.SystemSettingRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.exception.ZemnnniException;
import jakarta.annotation.PostConstruct;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

@Slf4j
@Service
public class SystemSettingService {

    /* 리프레시 토큰 만료 기간(일) - 기본 30일. admin-ui에서 이 키를 바꿀 수 있음 */
    public static final String REFRESH_TOKEN_EXPIRY_DAYS = "refresh.token.expiry.days";

    /* 부팅 시 DB에 값이 없으면 채워넣을 기본값 + 설명 - admin-ui 목록에도 이 설명이 그대로 노출됨.
       새 설정을 추가하고 싶으면 여기 한 줄만 늘리면 됨 */
    private static final Map<String, String[]> DEFAULTS = Map.of(
            REFRESH_TOKEN_EXPIRY_DAYS, new String[]{"30", "리프레시 토큰(자동 로그인 유지) 만료 기간 - 일 단위, 최대 " + RefreshTokenService.ABSOLUTE_MAX_DAYS + "일"}
    );

    private static final int SETTING_KEY_MAX_LENGTH = 100;
    private static final int SETTING_VALUE_MAX_LENGTH = 500;

    private final SystemSettingRepository settingRepository;
    private final Map<String, String> cache = new ConcurrentHashMap<>();

    public SystemSettingService(SystemSettingRepository settingRepository) {
        this.settingRepository = settingRepository;
    }

    @PostConstruct
    @Transactional
    public void init() {
        for (Map.Entry<String, String[]> entry : DEFAULTS.entrySet()) {
            settingRepository.findById(entry.getKey()).ifPresentOrElse(
                    existing -> {
                        cache.put(existing.getSettingKey(), existing.getSettingValue());
                        /* 설명(허용 범위 안내 포함)은 코드가 기준이라, 바뀌었으면 이미 있는 행에도 반영한다 */
                        if (!entry.getValue()[1].equals(existing.getDescription())) {
                            existing.setDescription(entry.getValue()[1]);
                            settingRepository.save(existing);
                        }
                    },
                    () -> {
                        SystemSetting seeded = SystemSetting.builder()
                                .settingKey(entry.getKey())
                                .settingValue(entry.getValue()[0])
                                .description(entry.getValue()[1])
                                .build();
                        settingRepository.save(seeded);
                        cache.put(entry.getKey(), entry.getValue()[0]);
                        log.info("[SystemSettingService] 기본 설정값 시딩 - key: {}, value: {}", entry.getKey(), entry.getValue()[0]);
                    });
        }
    }

    public int getInt(final String key, final int defaultValue) {
        final String value = cache.get(key);
        if (value == null) return defaultValue;
        try {
            return Integer.parseInt(value.trim());
        } catch (NumberFormatException e) {
            log.warn("[SystemSettingService] 정수로 변환 실패, 기본값 사용 - key: {}, value: {}", key, value);
            return defaultValue;
        }
    }

    public String getString(final String key, final String defaultValue) {
        return cache.getOrDefault(key, defaultValue);
    }

    /* admin-ui 목록 화면용 - description은 DB에 값이 있을 때만 채워짐 */
    public List<SystemSettingResponse> getAll() {
        return settingRepository.findAll().stream().map(SystemSettingResponse::of).toList();
    }

    @Transactional
    public SystemSettingResponse update(final String key, final String rawValue, final String adminUserId) {
        if (rawValue == null || rawValue.isBlank()) {
            throw new ZemnnniException(AuthErrorCode.SETTING_VALUE_REQUIRED);
        }
        final String value = rawValue.trim();
        InputText.check(key, "key", SETTING_KEY_MAX_LENGTH);
        InputText.check(value, "value", SETTING_VALUE_MAX_LENGTH);
        final SystemSetting setting = settingRepository.findById(key)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.SETTING_KEY_NOT_FOUND, key));

        if (REFRESH_TOKEN_EXPIRY_DAYS.equals(key)) {
            /* 토큰 절대 수명보다 길게 저장하면 화면에는 바뀐 것처럼 보여도 실제 로그인 유지는 절대 수명에서 끊긴다 */
            validatePositiveInt(key, value, 1, RefreshTokenService.ABSOLUTE_MAX_DAYS);
        }

        setting.setSettingValue(value);
        /* 응답에 수정자·수정일시가 나가므로 flush로 감사 값을 채운다 */
        settingRepository.saveAndFlush(setting);
        cache.put(key, value);

        log.info("[SystemSettingService] 설정 변경 - key: {}, value: {}, admin: {}", key, value, adminUserId);
        return SystemSettingResponse.of(setting);
    }

    private void validatePositiveInt(final String key, final String value, final int min, final int max) {
        final int parsed;
        try {
            parsed = Integer.parseInt(value.trim());
        } catch (NumberFormatException e) {
            throw new ZemnnniException(AuthErrorCode.SETTING_VALUE_NOT_INTEGER, key);
        }
        if (parsed < min || parsed > max) {
            throw new ZemnnniException(AuthErrorCode.SETTING_VALUE_OUT_OF_RANGE, key, min, max);
        }
    }
}
