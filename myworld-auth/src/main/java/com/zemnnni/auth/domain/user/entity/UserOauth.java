/**
 * @작성자 : jaemin.shin
 * @파일명 : UserOauth
 * @작성일 : 2026-06-26
 * @설명 : 통합회원 ↔ OAuth 제공자 연동 정보 (1유저 N개 OAuth 연결 지원)
 */
package com.zemnnni.auth.domain.user.entity;

import jakarta.persistence.*;
import lombok.*;

import java.time.LocalDateTime;

@Entity
@Table(
    name = "auth_user_oauth",
    uniqueConstraints = @UniqueConstraint(name = "uq_user_oauth_provider_uid", columnNames = {"provider", "provider_uid"})
)
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class UserOauth {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "user_id", length = 26, nullable = false)
    private String userId;

    @Column(nullable = false, length = 20)
    private String provider; /* KAKAO, GOOGLE */

    @Column(name = "provider_uid", nullable = false, length = 200)
    private String providerUid;

    @Column(length = 200)
    private String email;

    @Column(name = "profile_img", length = 500)
    private String profileImg;

    @Column(name = "created_at")
    private LocalDateTime createdAt;
}
