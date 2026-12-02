/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationSettingResponse
 * @작성일 : 2026-06-26
 * @설명 : 알림 설정 응답 DTO — 유저당 여러 건 리스트로 내려간다.
 */
package com.zemnnni.invest.domain.notification.dto;

import com.zemnnni.invest.domain.notification.entity.InvNotificationSetting;
import lombok.*;

import java.util.List;

@Getter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class NotificationSettingResponse {

    private String  id;
    private String  label;
    private String  notifyTime;
    private boolean active;
    private boolean emailEnabled;
    private String  emailAddress;
    private boolean kakaoEnabled;
    private boolean kakaoConnected; /* 카카오 토큰 저장 여부 (유저 공용) */
    private List<WatchStockResponse> stocks; /* 이 알림에 선택된 종목 목록 */

    public static NotificationSettingResponse from(InvNotificationSetting e, boolean kakaoConnected,
                                                    List<WatchStockResponse> stocks) {
        return NotificationSettingResponse.builder()
                .id(e.getId())
                .label(e.getLabel())
                .notifyTime(e.getNotifyTime())
                .active("Y".equals(e.getActiveYn()))
                .emailEnabled("Y".equals(e.getEmailYn()))
                .emailAddress(e.getEmailAddress())
                .kakaoEnabled("Y".equals(e.getKakaoYn()))
                .kakaoConnected(kakaoConnected)
                .stocks(stocks)
                .build();
    }
}
