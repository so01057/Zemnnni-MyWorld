package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import jakarta.persistence.UniqueConstraint;
import lombok.*;
import lombok.experimental.SuperBuilder;

/**
 * [AppDefaultIcon] 관리자가 앱별로 설정하는 전역 기본 PWA 아이콘 도메인 엔티티 클래스.
 *
 * <p>사용자별 커스텀 아이콘(UserAppIcon)이 없는 사용자에게 정적 SVG 대신 보여줄
 * 앱 단위 기본 아이콘 - appKey당 한 행만 존재하며, 재업로드 시 기존 행을 그대로 덮어쓴다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-07-28
 */
@Entity
@Table(name = "auth_app_default_icons", uniqueConstraints = @UniqueConstraint(columnNames = "app_key"))
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class AppDefaultIcon extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "app_key", nullable = false, length = 30, unique = true)
    private String appKey; /* "invest" | "portfolio" | "plan" 등 */

    @Column(name = "storage_prefix", nullable = false, length = 255)
    private String storagePrefix; /* 예: icons/_global/{appKey}/{id}/ */
}
