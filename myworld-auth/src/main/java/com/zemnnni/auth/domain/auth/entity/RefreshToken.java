/**
 * @작성자 : jaemin.shin
 * @파일명 : RefreshToken
 * @작성일 : 2026-07-31
 * @설명 : 장수명 리프레시 토큰 엔티티. 원문 토큰은 저장하지 않고 SHA-256 해시만 저장한다
 *         (비밀번호와 동일한 이유 - DB가 유출돼도 토큰 자체는 못 씀).
 *
 * 로테이션 체인: 토큰을 한 번 쓰면(rotate) 그 행은 revokedYn=Y로 바뀌고 replacedById가
 * 다음 토큰을 가리키며 rotatedDt에 그 시각이 남는다. 로그아웃·전체 끊기로 끊긴 토큰은 rotatedDt가 없다.
 * 갱신으로 바뀐 토큰이 유예가 지난 뒤 다시 들어오면, 답을 받지 못한 갱신으로 보고 이어 갈 수 있는 경우가 아니면
 * 그 사용자의 살아있는 토큰을 전부 무효화한다(RefreshTokenService). 이어 간 토큰에는 resumedDt가, 그때 버린 토큰에는 discardedDt가 남는다.
 */
package com.zemnnni.auth.domain.auth.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.*;
import lombok.*;
import lombok.experimental.SuperBuilder;
import java.time.LocalDateTime;


@Entity
@Table(name = "auth_refresh_token", indexes = {
        @Index(name = "idx_refresh_token_hash", columnList = "token_hash", unique = true),
        @Index(name = "idx_refresh_token_user", columnList = "user_id"),
        @Index(name = "idx_refresh_token_parent", columnList = "parent_id")
})
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class RefreshToken extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(name = "token_hash", nullable = false, length = 64, unique = true)
    private String tokenHash; /* SHA-256 hex (64자) */

    @Column(name = "expires_dt", nullable = false)
    private LocalDateTime expiresDt;

    /* 로그인(최초 발급) 기준 절대 만료 시각 - 로테이션해도 이어받아 늘어나지 않는다. 컬럼 추가 전 발급분은 null(다음 로테이션 때 채움) */
    @Column(name = "absolute_expires_dt")
    private LocalDateTime absoluteExpiresDt;

    @Column(name = "revoked_yn", length = 1, nullable = false)
    @Builder.Default
    private String revokedYn = "N";

    /* 로테이션으로 이 토큰을 대체한 다음 토큰의 id - 재사용 감지 시 추적용, 필수 아님 */
    @Column(name = "replaced_by_id", length = 26)
    private String replacedById;

    /* 갱신(rotate)으로 바뀐 시각. 갱신으로 바뀐 토큰에만 있고, 동시 갱신 유예는 이 값으로 판정한다 (V8) */
    @Column(name = "rotated_dt")
    private LocalDateTime rotatedDt;

    /* 이 토큰이 나온 갱신에 쓰인 토큰의 id. 로그인으로 처음 나온 토큰과 V11 전에 나온 토큰은 null (V11) */
    @Column(name = "parent_id", length = 26)
    private String parentId;

    /* 유예가 지난 뒤 이 토큰으로 이어 간 마지막 시각 (V11) */
    @Column(name = "resumed_dt")
    private LocalDateTime resumedDt;

    /* 이어 가면서 버린 시각. 버린 토큰에만 있고, 다시 들어오면 그 사용자의 토큰을 모두 끊는다 (V11) */
    @Column(name = "discarded_dt")
    private LocalDateTime discardedDt;
}
