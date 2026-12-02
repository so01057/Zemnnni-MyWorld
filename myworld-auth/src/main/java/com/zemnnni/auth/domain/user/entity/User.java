/**
 * @작성자 : jaemin.shin
 * @파일명 : User
 * @작성일 : 2026-06-02
 * @설명 : 회원 계정 정보 도메인 핵심 엔티티 객체
 */
package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import com.zemnnni.common.util.YnUtils;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "auth_users")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class User extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "login_id", unique = true, length = 50)
    private String loginId; /* 일반 로그인 ID (OAuth2 가입 시 null 가능) */

    @Column(length = 100)
    private String password; /* 일반 비밀번호 (OAuth2 가입 시 null 가능) */

    @Column(nullable = false, length = 50)
    private String nickname;

    @Column(nullable = false, length = 20)
    private String status; /* ACTIVE, INACTIVE, DELETED */

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn; /* 'Y' / 'N' */

    @Column(length = 100)
    private String email; /* 통합 이메일 */

    @Enumerated(EnumType.STRING)
    @Column(name = "auth_provider", length = 20, nullable = false)
    @Builder.Default
    private AuthProvider authProvider = AuthProvider.LOCAL; /* 인증 수단 */

    @Column(name = "oauth2_id", length = 200)
    private String oauth2Id; /* OAuth2 provider의 고유 사용자 ID */

    @Column(name = "identity_verified", length = 1, nullable = false)
    @Builder.Default
    private String identityVerified = YnUtils.N; /* 토스 본인인증 완료 여부 */
}
