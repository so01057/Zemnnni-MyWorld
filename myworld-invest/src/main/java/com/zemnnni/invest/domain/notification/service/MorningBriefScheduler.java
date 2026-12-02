/**
 * @작성자 : jaemin.shin
 * @파일명 : MorningBriefScheduler
 * @작성일 : 2026-06-26
 * @설명 : 매분 실행 — 현재 시각(HH:mm, KST)과 일치하는 사용자에게 모닝 브리핑 발송
 */
package com.zemnnni.invest.domain.notification.service;

import com.zemnnni.common.mail.EmailNotificationService;
import com.zemnnni.invest.domain.notification.entity.InvNotificationSetting;
import com.zemnnni.invest.domain.notification.entity.InvUserKakaoAuth;
import com.zemnnni.invest.domain.notification.entity.InvWatchStock;
import lombok.extern.slf4j.Slf4j;
import org.springframework.scheduling.annotation.Scheduled;

import java.time.LocalTime;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.List;

@Slf4j
public class MorningBriefScheduler {

    private static final ZoneId             KST       = ZoneId.of("Asia/Seoul");
    private static final DateTimeFormatter  TIME_FMT  = DateTimeFormatter.ofPattern("HH:mm");

    private final NotificationSettingService notificationSettingService;
    private final MorningBriefService        morningBriefService;
    private final EmailNotificationService   emailService;
    private final KakaoNotificationService   kakaoService;

    public MorningBriefScheduler(NotificationSettingService notificationSettingService,
                                  MorningBriefService morningBriefService,
                                  EmailNotificationService emailService,
                                  KakaoNotificationService kakaoService) {
        this.notificationSettingService = notificationSettingService;
        this.morningBriefService        = morningBriefService;
        this.emailService               = emailService;
        this.kakaoService               = kakaoService;
    }

    /* 매분 0초에 실행 */
    @Scheduled(cron = "0 * * * * *")
    public void run() {
        String now = ZonedDateTime.now(KST).format(TIME_FMT);
        List<InvNotificationSetting> targets = notificationSettingService.findActiveByTime(now);
        if (targets.isEmpty()) return;

        log.info("[MorningBriefScheduler] 브리핑 발송 시작 - 시각: {}, 대상: {}명", now, targets.size());

        for (InvNotificationSetting setting : targets) {
            try {
                dispatch(setting);
            } catch (Exception e) {
                log.error("[MorningBriefScheduler] 브리핑 발송 오류 - userId: {}: {}", setting.getUserId(), e.getMessage());
            }
        }
    }

    /* 즉시 발송 (테스트 / 수동 트리거) */
    public void dispatchNow(String userId, String settingId) {
        InvNotificationSetting setting = notificationSettingService.getOwnedSettingEntity(userId, settingId);
        dispatch(setting);
    }

    private void dispatch(InvNotificationSetting setting) {
        String userId = setting.getUserId();
        List<InvWatchStock> watchList = notificationSettingService.getIncludedWatchStocks(setting.getId());

        /* 이메일 발송 */
        if ("Y".equals(setting.getEmailYn())
                && setting.getEmailAddress() != null
                && !setting.getEmailAddress().isBlank()) {
            try {
                String html    = morningBriefService.buildHtmlEmail(userId, watchList);
                String subject = "📊 " + (setting.getLabel() != null ? setting.getLabel() : "모닝 브리핑")
                        + " · " + ZonedDateTime.now(KST).toLocalDate();
                emailService.send(setting.getEmailAddress(), subject, html);
            } catch (Exception e) {
                log.error("[MorningBriefScheduler] 이메일 발송 실패 - userId: {}: {}", userId, e.getMessage());
            }
        }

        /* 카카오톡 발송 */
        if ("Y".equals(setting.getKakaoYn())) {
            InvUserKakaoAuth auth = notificationSettingService.getKakaoAuth(userId);
            if (auth != null && auth.getKakaoAccessToken() != null) {
                try {
                    String text = morningBriefService.buildKakaoText(userId, watchList);
                    kakaoService.sendToMe(auth, text);
                } catch (Exception e) {
                    log.error("[MorningBriefScheduler] 카카오 발송 실패 - userId: {}: {}", userId, e.getMessage());
                }
            }
        }
    }
}
