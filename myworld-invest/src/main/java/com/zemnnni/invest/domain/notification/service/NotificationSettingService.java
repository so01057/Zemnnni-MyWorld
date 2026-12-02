/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationSettingService
 * @작성일 : 2026-06-26
 * @설명 : 알림 설정(리스트) CRUD + 알림별 종목 선택 관리 + 카카오 연결(유저 공용)
 */
package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.common.exception.CommonErrorCode;
import com.zemnnni.common.exception.ZemnnniException;
import com.zemnnni.common.util.UlidUtils;
import com.zemnnni.invest.domain.notification.dto.*;
import com.zemnnni.invest.domain.notification.entity.InvNotificationSetting;
import com.zemnnni.invest.domain.notification.entity.InvUserKakaoAuth;
import com.zemnnni.invest.domain.notification.entity.InvWatchStock;
import com.zemnnni.invest.domain.notification.repository.NotificationSettingRepository;
import com.zemnnni.invest.domain.notification.repository.UserKakaoAuthRepository;
import com.zemnnni.invest.domain.notification.repository.WatchStockRepository;
import com.zemnnni.invest.global.exception.InvestErrorCode;
import lombok.extern.slf4j.Slf4j;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

@Slf4j
public class NotificationSettingService {

    private final NotificationSettingRepository notificationSettingRepository;
    private final WatchStockRepository          watchStockRepository;
    private final UserKakaoAuthRepository       userKakaoAuthRepository;

    public NotificationSettingService(NotificationSettingRepository notificationSettingRepository,
                                      WatchStockRepository watchStockRepository,
                                      UserKakaoAuthRepository userKakaoAuthRepository) {
        this.notificationSettingRepository = notificationSettingRepository;
        this.watchStockRepository          = watchStockRepository;
        this.userKakaoAuthRepository       = userKakaoAuthRepository;
    }

    /* ── 알림 설정 목록 조회 ── */
    public List<NotificationSettingResponse> getSettings(String userId) {
        boolean kakaoConnected = isKakaoConnected(userId);
        return notificationSettingRepository.findAllByUserIdOrderByCreateDtAsc(userId).stream()
                .map(e -> NotificationSettingResponse.from(e, kakaoConnected, getWatchList(e.getId())))
                .toList();
    }

    /* ── 알림 설정 추가 ── */
    public NotificationSettingResponse createSetting(String userId, NotificationSettingRequest req) {
        InvNotificationSetting setting = InvNotificationSetting.builder()
                .id(UlidUtils.generate())
                .userId(userId)
                .label(req.getLabel() != null && !req.getLabel().isBlank() ? req.getLabel() : "브리핑")
                .notifyTime(normalizeNotifyTime(req.getNotifyTime()))
                .activeYn(req.isActive() ? "Y" : "N")
                .emailYn(req.isEmailEnabled() ? "Y" : "N")
                .emailAddress(req.getEmailAddress())
                .kakaoYn(req.isKakaoEnabled() ? "Y" : "N")
                .createDt(LocalDateTime.now())
                .build();

        InvNotificationSetting saved = notificationSettingRepository.save(setting);
        log.info("[NotificationSettingService] 알림 설정 추가 - userId: {}, id: {}, time: {}", userId, saved.getId(), saved.getNotifyTime());
        return NotificationSettingResponse.from(saved, isKakaoConnected(userId), List.of());
    }

    /* ── 알림 설정 수정 ── */
    public NotificationSettingResponse updateSetting(String userId, String settingId, NotificationSettingRequest req) {
        InvNotificationSetting setting = getOwnedSetting(userId, settingId);

        setting.setLabel(req.getLabel() != null && !req.getLabel().isBlank() ? req.getLabel() : setting.getLabel());
        setting.setNotifyTime(normalizeNotifyTime(req.getNotifyTime()));
        setting.setActiveYn(req.isActive() ? "Y" : "N");
        setting.setEmailYn(req.isEmailEnabled() ? "Y" : "N");
        setting.setEmailAddress(req.getEmailAddress());
        setting.setKakaoYn(req.isKakaoEnabled() ? "Y" : "N");
        setting.setModifyDt(LocalDateTime.now());

        InvNotificationSetting saved = notificationSettingRepository.save(setting);
        log.info("[NotificationSettingService] 알림 설정 수정 - userId: {}, id: {}", userId, settingId);
        return NotificationSettingResponse.from(saved, isKakaoConnected(userId), getWatchList(settingId));
    }

    /* ── 알림 설정 삭제 (소속 종목 선택도 함께 삭제) ── */
    @Transactional
    public void deleteSetting(String userId, String settingId) {
        getOwnedSetting(userId, settingId);
        watchStockRepository.deleteAllBySettingId(settingId);
        notificationSettingRepository.deleteById(settingId);
        log.info("[NotificationSettingService] 알림 설정 삭제 - userId: {}, id: {}", userId, settingId);
    }

    private InvNotificationSetting getOwnedSetting(String userId, String settingId) {
        InvNotificationSetting setting = notificationSettingRepository.findById(settingId)
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.NOTIFICATION_SETTING_NOT_FOUND));
        if (!setting.getUserId().equals(userId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
        return setting;
    }

    /* ── 알림별 선택 종목 목록 조회 ── */
    public List<WatchStockResponse> getWatchList(String settingId) {
        return watchStockRepository.findAllBySettingIdOrderBySortOrderAscCreateDtAsc(settingId)
                .stream()
                .map(WatchStockResponse::from)
                .toList();
    }

    /* ── 알림별 종목 추가 (이미 있으면 include 여부만 갱신) ── */
    public WatchStockResponse addOrUpdateWatchStock(String userId, String settingId, WatchStockRequest req) {
        getOwnedSetting(userId, settingId);

        InvWatchStock stock = watchStockRepository.findBySettingIdAndStockCode(settingId, req.getStockCode())
                .orElseGet(() -> InvWatchStock.builder()
                        .id(UlidUtils.generate())
                        .settingId(settingId)
                        .stockCode(req.getStockCode())
                        .createDt(LocalDateTime.now())
                        .build());

        stock.setStockName(req.getStockName());
        stock.setCountry(req.getCountry());
        stock.setIncludeYn(req.isInclude() ? "Y" : "N");

        InvWatchStock saved = watchStockRepository.save(stock);
        log.info("[NotificationSettingService] 알림별 종목 저장 - settingId: {}, stockCode: {}", settingId, req.getStockCode());
        return WatchStockResponse.from(saved);
    }

    /* ── 알림별 종목 삭제 ── */
    public void deleteWatchStock(String userId, String settingId, String id) {
        getOwnedSetting(userId, settingId);
        InvWatchStock stock = watchStockRepository.findById(id)
                .orElseThrow(() -> new ZemnnniException(InvestErrorCode.WATCH_STOCK_NOT_FOUND));
        if (!stock.getSettingId().equals(settingId)) {
            throw new ZemnnniException(CommonErrorCode.FORBIDDEN);
        }
        watchStockRepository.deleteById(id);
        log.info("[NotificationSettingService] 알림별 종목 삭제 - settingId: {}, id: {}", settingId, id);
    }

    /* ── Kakao 토큰 저장 (유저 공용 — 여러 알림 설정이 공유) ── */
    public void saveKakaoTokens(String userId, String encryptedAccessToken,
                                 String encryptedRefreshToken, LocalDateTime expiresAt) {
        InvUserKakaoAuth auth = userKakaoAuthRepository.findByUserId(userId)
                .orElseGet(() -> InvUserKakaoAuth.builder()
                        .id(UlidUtils.generate())
                        .userId(userId)
                        .createDt(LocalDateTime.now())
                        .build());

        auth.setKakaoAccessToken(encryptedAccessToken);
        auth.setKakaoRefreshToken(encryptedRefreshToken);
        auth.setKakaoTokenExpiresAt(expiresAt);
        auth.setModifyDt(LocalDateTime.now());

        userKakaoAuthRepository.save(auth);
        log.info("[NotificationSettingService] 카카오 토큰 저장 완료 - userId: {}", userId);
    }

    /* ── Kakao 연결 해제 ── */
    public void disconnectKakao(String userId) {
        userKakaoAuthRepository.findByUserId(userId).ifPresent(a -> {
            a.setKakaoAccessToken(null);
            a.setKakaoRefreshToken(null);
            a.setKakaoTokenExpiresAt(null);
            a.setModifyDt(LocalDateTime.now());
            userKakaoAuthRepository.save(a);
        });
        log.info("[NotificationSettingService] 카카오 연결 해제 - userId: {}", userId);
    }

    private boolean isKakaoConnected(String userId) {
        return userKakaoAuthRepository.findByUserId(userId)
                .map(a -> a.getKakaoAccessToken() != null && !a.getKakaoAccessToken().isBlank())
                .orElse(false);
    }

    /* ── 내부: 카카오 발송용 인증 정보 조회 ── */
    public InvUserKakaoAuth getKakaoAuth(String userId) {
        return userKakaoAuthRepository.findByUserId(userId).orElse(null);
    }

    /* ── 내부: 소유 확인 후 설정 엔티티 반환 (테스트 발송 용) ── */
    public InvNotificationSetting getOwnedSettingEntity(String userId, String settingId) {
        return getOwnedSetting(userId, settingId);
    }

    /* ── 내부: 스케줄러용 활성 알림 설정 조회 ── */
    public List<InvNotificationSetting> findActiveByTime(String notifyTime) {
        return notificationSettingRepository.findAllByActiveYnAndNotifyTime("Y", notifyTime);
    }

    /* ── 내부: 브리핑 포함 종목 조회 (스케줄러) ── */
    public List<InvWatchStock> getIncludedWatchStocks(String settingId) {
        return watchStockRepository.findAllBySettingIdOrderBySortOrderAscCreateDtAsc(settingId)
                .stream()
                .filter(s -> "Y".equals(s.getIncludeYn()))
                .toList();
    }

    private static final Pattern NOTIFY_TIME = Pattern.compile("^(\\d{1,2}):(\\d{2})$");

    /* 스케줄러가 매분 "HH:mm" 문자열과 정확히 일치하는 행을 찾으므로, "9:00" 같은 값은 "09:00"으로 맞추고 범위 밖은 거부한다 */
    static String normalizeNotifyTime(final String raw) {
        final Matcher m = raw == null ? null : NOTIFY_TIME.matcher(raw.trim());
        if (m == null || !m.matches()) {
            throw new ZemnnniException(InvestErrorCode.NOTIFY_TIME_INVALID, raw);
        }
        final int hour = Integer.parseInt(m.group(1));
        final int minute = Integer.parseInt(m.group(2));
        if (hour > 23 || minute > 59) {
            throw new ZemnnniException(InvestErrorCode.NOTIFY_TIME_INVALID, raw);
        }
        return String.format("%02d:%02d", hour, minute);
    }
}
