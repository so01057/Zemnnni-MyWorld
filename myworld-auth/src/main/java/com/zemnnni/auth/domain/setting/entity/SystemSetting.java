/**
 * @작성자 : jaemin.shin
 * @파일명 : SystemSetting
 * @작성일 : 2026-07-31
 * @설명 : 재기동 없이 런타임에 값을 바꿀 수 있어야 하는 설정(예: 리프레시 토큰 만료일)을
 *         key-value로 보관하는 엔티티. 관리자가 admin-ui에서 직접 수정한다.
 */
package com.zemnnni.auth.domain.setting.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "auth_system_setting")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class SystemSetting extends BaseEntity {

    @Id
    @Column(name = "setting_key", length = 100)
    private String settingKey;

    @Column(name = "setting_value", length = 500, nullable = false)
    private String settingValue;

    /* admin-ui 설정 목록 화면에 그대로 노출 - 관리자가 뭘 바꾸는 건지 알 수 있도록 */
    @Column(name = "description", length = 500)
    private String description;
    /* Persistable(BaseEntity): PK는 설정 키 */
    @Override
    public String getId() {
        return settingKey;
    }
}
