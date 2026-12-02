/**
 * @작성자 : jaemin.shin
 * @파일명 : NotificationSettingRequest
 * @작성일 : 2026-06-26
 * @설명 : 알림 설정 저장 요청 DTO
 */
package com.zemnnni.invest.domain.notification.dto;

import lombok.*;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class NotificationSettingRequest {

    private String  label;         /* 알림 항목 이름 */
    private String  notifyTime;    /* HH:mm */
    private boolean active;
    private boolean emailEnabled;
    private String  emailAddress;
    private boolean kakaoEnabled;
}
