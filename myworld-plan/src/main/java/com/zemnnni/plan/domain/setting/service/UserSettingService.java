/* ==========================================================================
   [myworld-plan] 사용자 캘린더 개인화 설정 비즈니스 로직 처리 클래스 (UserSettingService.java)
   ========================================================================== */

package com.zemnnni.plan.domain.setting.service;

import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.common.util.YnUtils;
import com.zemnnni.plan.domain.setting.dto.UserSettingResponse;
import com.zemnnni.plan.domain.setting.dto.UserSettingUpdateRequest;
import com.zemnnni.plan.domain.setting.entity.PlanUserSetting;
import com.zemnnni.plan.domain.setting.repository.PlanUserSettingRepository;
import com.zemnnni.plan.global.exception.PlanErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

@Slf4j
@Service
@Transactional(readOnly = true)
public class UserSettingService {

    /* 수동 주기 설정값 허용 범위 - 자동 평균 클램프(21~45)보다 여유를 둬 극단적으로 불규칙한 사용자도 입력 가능 */
    private static final int MIN_MANUAL_CYCLE_LENGTH = 15;
    private static final int MAX_MANUAL_CYCLE_LENGTH = 60;

    /* 평균 계산에 사용할 "최근 N주기" 허용 범위 - 최소 2개는 있어야 간격 평균이 의미가 있고,
       최대 24개(약 2년치)로 막아 너무 오래된 기록까지 끌어오지 않게 함 */
    private static final int MIN_HISTORY_CYCLE_COUNT = 2;
    private static final int MAX_HISTORY_CYCLE_COUNT = 24;

    private final PlanUserSettingRepository userSettingRepository;

    /* 수동 생성자 주입 강제 표준 준수 */
    public UserSettingService(PlanUserSettingRepository userSettingRepository) {
        this.userSettingRepository = userSettingRepository;
    }

    public UserSettingResponse getSettings(final String userId) {
        return userSettingRepository.findByUserId(userId)
                .map(UserSettingResponse::of)
                .orElseGet(UserSettingResponse::defaults);
    }

    @Transactional
    public UserSettingResponse updateSettings(final UserSettingUpdateRequest request, final String userId) {
        if (request.getDefaultCycleLength() != null
                && (request.getDefaultCycleLength() < MIN_MANUAL_CYCLE_LENGTH || request.getDefaultCycleLength() > MAX_MANUAL_CYCLE_LENGTH)) {
            throw new ZemnnniException(PlanErrorCode.CYCLE_LENGTH_OUT_OF_RANGE, MIN_MANUAL_CYCLE_LENGTH, MAX_MANUAL_CYCLE_LENGTH);
        }
        if (request.getHistoryCycleCount() != null
                && (request.getHistoryCycleCount() < MIN_HISTORY_CYCLE_COUNT || request.getHistoryCycleCount() > MAX_HISTORY_CYCLE_COUNT)) {
            throw new ZemnnniException(PlanErrorCode.HISTORY_CYCLE_COUNT_OUT_OF_RANGE, MIN_HISTORY_CYCLE_COUNT, MAX_HISTORY_CYCLE_COUNT);
        }

        final PlanUserSetting entity = userSettingRepository.findByUserId(userId).orElse(null);
        final PlanUserSetting toSave;
        if (entity == null) {
            toSave = PlanUserSetting.builder()
                    .id(UlidUtils.generate())
                    .userId(userId)
                    .build();
        } else {
            toSave = entity;
        }

        toSave.setShowHolidaysYn(normalizeYn(request.getShowHolidaysYn()));
        toSave.setShowAnniversariesYn(normalizeYn(request.getShowAnniversariesYn()));
        toSave.setShowPeriodYn(normalizeYn(request.getShowPeriodYn()));
        toSave.setDefaultCycleLength(request.getDefaultCycleLength());
        toSave.setHistoryCycleCount(request.getHistoryCycleCount());
        toSave.setNotificationTime(request.getNotificationTime());
        toSave.setDueDateNotificationYn(normalizeYn(request.getDueDateNotificationYn()));

        userSettingRepository.save(toSave);
        log.info("[UserSettingService] 개인화 설정 저장 완료 - User: {}, defaultCycleLength: {}, historyCycleCount: {}",
                userId, request.getDefaultCycleLength(), request.getHistoryCycleCount());
        return UserSettingResponse.of(toSave);
    }

    private String normalizeYn(final String value) {
        return YnUtils.isN(value) ? YnUtils.N : YnUtils.Y;
    }
}
