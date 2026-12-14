package com.zemnnni.auth.domain.user.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

/**
 * [UserPreference] 글로벌 사용자 개인화 설정 도메인 엔티티 클래스.
 *
 * <p>이 클래스는 회원 계정별 글로벌 테마 설정(다크모드 등)과 다국어 설정 정보를 보관합니다.
 * 1:1 관계의 격리 분리 테이블을 지향합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-05
 */
@Entity
@Table(name = "auth_user_preferences")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class UserPreference extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id; /* VARCHAR(26) - ULID PK */

    @Column(name = "user_id", unique = true, nullable = false, length = 26)
    private String userId; /* VARCHAR(26) - 회원 ID (ULID FK) */

    @Column(name = "dark_mode_yn", length = 1, nullable = false)
    private String darkModeYn; /* 옮기는 동안만 유지: themeModeCd가 DARK면 Y, 아니면 N으로 함께 저장 */

    @Column(name = "theme_mode_cd", length = 50, nullable = false)
    private String themeModeCd; /* auth_code THEME_MODE 그룹 (SYSTEM, LIGHT, DARK) */

    @Column(nullable = false, length = 10)
    private String language; /* 기본 언어 (ko, en 등) */

    /* nullable 허용 - 기존 운영 데이터에 컬럼을 추가하는 ALTER TABLE이 NOT NULL 제약으로 실패하지 않도록,
       DB 제약은 완화하고 기본값 보정은 서비스 레이어(getUserPreference)에서 처리한다 */
    @Column(name = "accent_color", length = 7)
    private String accentColor; /* 포인트 컬러 - '#RRGGBB' 7자리 HEX 문자열 고정 규격 */
}
