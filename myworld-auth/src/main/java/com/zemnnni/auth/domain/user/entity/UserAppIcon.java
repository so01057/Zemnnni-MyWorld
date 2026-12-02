package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Index;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;
import java.time.LocalDateTime;


/**
 * [UserAppIcon] 사용자별 · 앱별 커스텀 PWA 아이콘 도메인 엔티티 클래스.
 *
 * <p>사용자가 새 아이콘을 업로드하면 기존 ACTIVE 레코드는 즉시 삭제되지 않고 ORPHANED로 전환되며,
 * 배치가 유예기간 경과 후 스토리지 오브젝트와 함께 정리한다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-08
 */
@Entity
@Table(name = "auth_user_app_icons",
        indexes = @Index(name = "idx_user_app_icon_lookup", columnList = "user_id, app_key, status"))
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class UserAppIcon extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId; /* VARCHAR(26) - 회원 ID (ULID FK) */

    @Column(name = "app_key", nullable = false, length = 30)
    private String appKey; /* "invest" | "portfolio" */

    @Column(name = "storage_prefix", nullable = false, length = 255)
    private String storagePrefix; /* 예: icons/{userId}/{appKey}/{id}/ */

    @Column(nullable = false, length = 20)
    private String status; /* ACTIVE, ORPHANED - IconStatus 참고 */

    @Column(name = "orphaned_dt")
    private LocalDateTime orphanedDt; /* ORPHANED 전환 시각 - 정리 배치 유예기간 기산점 */
}
