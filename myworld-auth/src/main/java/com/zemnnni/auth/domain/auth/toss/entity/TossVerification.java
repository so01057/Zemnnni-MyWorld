package com.zemnnni.auth.domain.auth.toss.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "auth_toss_verifications")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class TossVerification extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "user_id", length = 26)
    private String userId; /* 완료 후 연동될 통합회원 ID (사전 로그인 시), null 가능 */

    @Column(name = "verification_id", length = 100)
    private String verificationId; /* Toss Payments 검증 ID */

    @Column(length = 20)
    @Builder.Default
    private String status = "REQUESTED"; /* REQUESTED, DONE, FAILED */

    @Column(name = "verified_name", length = 50)
    private String verifiedName; /* 검증된 실명 */

    @Column(name = "verified_phone", length = 20)
    private String verifiedPhone; /* 검증된 전화번호 */

    @Column(name = "verified_birthday", length = 10)
    private String verifiedBirthday; /* 검증된 생년월일 (YYYY-MM-DD) */

    @Column(name = "callback_url", length = 500)
    private String callbackUrl; /* 검증 완료 후 리다이렉트 URL */
}
