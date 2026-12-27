package com.zemnnni.auth.domain.user.service;

import com.zemnnni.auth.domain.auth.support.UserRowLock;
import com.zemnnni.auth.domain.code.ThemeModeCode;
import com.zemnnni.auth.domain.code.repository.AuthCodeRepository;
import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.auth.global.validation.InputText;
import com.zemnnni.common.constants.Language;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.auth.domain.user.dto.UserPreferenceResponse;
import com.zemnnni.auth.domain.user.dto.UserPreferenceUpdateRequest;
import com.zemnnni.auth.domain.user.entity.UserPreference;
import com.zemnnni.auth.domain.user.repository.UserPreferenceRepository;
import jakarta.persistence.EntityManager;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/**
 * [UserPreferenceService] 사용자 글로벌 개인화 설정 처리 비즈니스 서비스 클래스.
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Slf4j
@Service
@Transactional(readOnly = true)
public class UserPreferenceService {

    private static final String DEFAULT_ACCENT_COLOR = "#3172E0";
    private static final int THEME_MODE_MAX_LENGTH = 50;
    private static final int LANGUAGE_MAX_LENGTH = 10;
    private static final java.util.regex.Pattern HEX_COLOR_PATTERN = java.util.regex.Pattern.compile("^#[0-9A-Fa-f]{6}$");

    private final UserPreferenceRepository userPreferenceRepository;
    private final AuthCodeRepository authCodeRepository;
    private final UserRowLock userRowLock;
    private final EntityManager entityManager;

    /* 수동 생성자 주입 표준 */
    public UserPreferenceService(UserPreferenceRepository userPreferenceRepository, AuthCodeRepository authCodeRepository,
                                 UserRowLock userRowLock, EntityManager entityManager) {
        this.userPreferenceRepository = userPreferenceRepository;
        this.authCodeRepository = authCodeRepository;
        this.userRowLock = userRowLock;
        this.entityManager = entityManager;
    }

    /**
     * 특정 사용자의 글로벌 개인화 설정 정보를 조회합니다.
     * (설정이 존재하지 않는 경우 기본 설정 레코드를 자동 기입합니다)
     *
     * @param userId 회원 고유 ID
     * @return 개인화 설정 응답 DTO
     */
    @Transactional
    public UserPreferenceResponse getUserPreference(final String userId) {
        log.debug("[UserPreferenceService] 개인화 설정 조회 시작 - User: {}", userId);

        UserPreference pref = userPreferenceRepository.findByUserId(userId)
                .orElseGet(() -> createDefault(userId));

        /* accent_color 컬럼 추가 이전에 생성된 기존 레코드는 null일 수 있어, 조회 시점에 기본값으로 보정해 채워 넣는다 */
        if (pref.getAccentColor() == null) {
            lockActiveUser(userId);
            entityManager.refresh(pref);
            if (pref.getAccentColor() == null) {
                pref.setAccentColor(DEFAULT_ACCENT_COLOR);
                pref = userPreferenceRepository.save(pref);
            }
        }

        return UserPreferenceResponse.of(pref);
    }

    /**
     * 특정 사용자의 글로벌 개인화 설정 정보를 수정합니다.
     * 사용자 행을 먼저 잠그고 잠근 뒤의 값에 고친다. 이미 탈퇴한 회원은 없는 회원과 같게 답한다.
     *
     * @param userId 회원 고유 ID
     * @param request 변경 요청 정보 DTO
     * @return 변경 완료된 설정 응답 DTO
     */
    @Transactional
    public UserPreferenceResponse updateUserPreference(final String userId, final UserPreferenceUpdateRequest request) {
        log.debug("[UserPreferenceService] 개인화 설정 수정 시작 - User: {}", userId);

        lockActiveUser(userId);
        UserPreference pref = userPreferenceRepository.findByUserId(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.PREFERENCE_NOT_FOUND));

        /* themeModeCd가 오면 그 값이 이기고, darkModeYn만 오면 Y → DARK, N → LIGHT로 옮긴다 */
        InputText.check(request.getThemeModeCd(), "themeModeCd", THEME_MODE_MAX_LENGTH);
        if (request.getThemeModeCd() != null) {
            String themeModeCd = request.getThemeModeCd().trim().toUpperCase();
            if (!authCodeRepository.existsByGroupCodeAndCodeAndUseYn(ThemeModeCode.GROUP, themeModeCd, YnUtils.Y)) {
                throw new ZemnnniException(AuthErrorCode.THEME_MODE_VALUE_INVALID, request.getThemeModeCd());
            }
            applyThemeMode(pref, themeModeCd);
        } else if (request.getDarkModeYn() != null) {
            String yn = request.getDarkModeYn().trim().toUpperCase();
            if (!YnUtils.Y.equals(yn) && !YnUtils.N.equals(yn)) {
                throw new ZemnnniException(AuthErrorCode.DARK_MODE_VALUE_INVALID);
            }
            applyThemeMode(pref, ThemeModeCode.fromDarkModeYn(yn));
        }

        if (request.getLanguage() != null && !request.getLanguage().isBlank()) {
            InputText.check(request.getLanguage().trim(), "language", LANGUAGE_MAX_LENGTH);
            pref.setLanguage(request.getLanguage().trim());
        }

        if (request.getAccentColor() != null) {
            String color = request.getAccentColor().trim();
            if (!HEX_COLOR_PATTERN.matcher(color).matches()) {
                throw new ZemnnniException(AuthErrorCode.ACCENT_COLOR_INVALID);
            }
            pref.setAccentColor(color.toUpperCase());
        }

        UserPreference saved = userPreferenceRepository.save(pref);

        log.info("[UserPreferenceService] 개인화 설정 수정 성공 - User: {}, ThemeMode: {}", userId, saved.getThemeModeCd());
        return UserPreferenceResponse.of(saved);
    }

    /* 사용자 행을 잠근다. 이미 탈퇴한 회원은 없는 회원과 같게 답한다 */
    private void lockActiveUser(final String userId) {
        userRowLock.lockActiveUser(userId)
                .orElseThrow(() -> new ZemnnniException(AuthErrorCode.USER_NOT_FOUND));
    }

    /* 사용자 행을 먼저 잠그고, 그사이 다른 요청이 만들었는지 다시 본 뒤 만든다 */
    private UserPreference createDefault(final String userId) {
        lockActiveUser(userId);
        return userPreferenceRepository.findByUserId(userId).orElseGet(() -> {
            log.info("[UserPreferenceService] 개인화 설정 데이터가 존재하지 않아 기본값으로 생성합니다. User: {}", userId);
            return userPreferenceRepository.save(UserPreference.builder()
                    .id(UlidUtils.generate())
                    .userId(userId)
                    .themeModeCd(ThemeModeCode.SYSTEM)
                    .darkModeYn(YnUtils.N)
                    .language(Language.KOREAN.value())
                    .accentColor(DEFAULT_ACCENT_COLOR)
                    .build());
        });
    }

    /* dark_mode_yn 컬럼을 지우기 전까지 두 값을 함께 맞춰 저장한다 */
    private void applyThemeMode(final UserPreference pref, final String themeModeCd) {
        pref.setThemeModeCd(themeModeCd);
        pref.setDarkModeYn(ThemeModeCode.toDarkModeYn(themeModeCd));
    }
}
