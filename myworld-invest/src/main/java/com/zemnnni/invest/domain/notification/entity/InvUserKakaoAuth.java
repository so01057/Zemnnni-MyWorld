/**
 * @작성자 : jaemin.shin
 * @파일명 : InvUserKakaoAuth
 * @작성일 : 2026-07-02
 * @설명 : 유저별 카카오톡 OAuth 연결 정보 — 알림 설정이 여러 개여도 카카오 연결은 유저당 1회.
 *         Access/Refresh 토큰은 AES-256-GCM 암호화 저장.
 */
package com.zemnnni.invest.domain.notification.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(name = "inv_user_kakao_auth")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class InvUserKakaoAuth {

    @Id
    @Column(length = 26, nullable = false)
    private String id;

    @Column(name = "user_id", length = 26, nullable = false, unique = true)
    private String userId;

    /* AES-256-GCM 암호화 저장 */
    @Column(name = "kakao_access_token", length = 2000)
    private String kakaoAccessToken;

    /* AES-256-GCM 암호화 저장 */
    @Column(name = "kakao_refresh_token", length = 2000)
    private String kakaoRefreshToken;

    @Column(name = "kakao_token_expires_at")
    private LocalDateTime kakaoTokenExpiresAt;

    @Column(name = "create_dt", nullable = false)
    private LocalDateTime createDt;

    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;
}
