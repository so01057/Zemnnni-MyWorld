/**
 * @작성자 : jaemin.shin
 * @파일명 : InvNotificationSetting
 * @작성일 : 2026-06-26
 * @설명 : 사용자별 모닝 브리핑 알림 설정 엔티티 — 한 유저가 여러 개 등록 가능.
 *         카카오 OAuth 토큰은 InvUserKakaoAuth 로 분리 관리(유저당 1개, 알림 설정과 무관하게 공유).
 */
package com.zemnnni.invest.domain.notification.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_notification_setting")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class InvNotificationSetting {

    @Id
    @Column(length = 26, nullable = false)
    private String id;

    @Column(name = "user_id", length = 26, nullable = false)
    private String userId;

    /* 알림 항목 이름 (예: "국내 브리핑", "해외 저녁 브리핑") */
    @Column(name = "label", length = 50)
    private String label;

    /* 알림 발송 시각 (HH:mm, KST 기준) */
    @Column(name = "notify_time", length = 5, nullable = false)
    private String notifyTime;

    /* 알림 활성 여부 */
    @Column(name = "active_yn", length = 1, nullable = false)
    private String activeYn;

    /* Gmail 발송 여부 */
    @Column(name = "email_yn", length = 1, nullable = false)
    private String emailYn;

    /* 수신 이메일 주소 */
    @Column(name = "email_address", length = 255)
    private String emailAddress;

    /* 카카오톡 발송 여부 (연결 자체는 InvUserKakaoAuth 참조) */
    @Column(name = "kakao_yn", length = 1, nullable = false)
    private String kakaoYn;

    @Column(name = "create_dt", nullable = false)
    private LocalDateTime createDt;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
