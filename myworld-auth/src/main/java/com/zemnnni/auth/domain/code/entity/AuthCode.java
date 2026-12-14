/**
 * @작성자 : zemnnni
 * @파일명 : AuthCode
 * @작성일 : 2026-12-14
 * @설명 : auth 서비스의 코드 값(auth_code). 그룹(auth_code_group)마다 선택지 목록을 보관한다.
 *         예: THEME_MODE 그룹의 SYSTEM, LIGHT, DARK.
 */
package com.zemnnni.auth.domain.code.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;
import lombok.experimental.SuperBuilder;

@Entity
@Table(name = "auth_code")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class AuthCode extends BaseEntity {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "group_code", length = 50, nullable = false)
    private String groupCode;

    @Column(name = "code", length = 50, nullable = false)
    private String code;

    @Column(name = "code_name", length = 100, nullable = false)
    private String codeName;

    @Column(name = "sort_order", nullable = false)
    private Integer sortOrder;

    @Column(name = "etc_yn", length = 1, nullable = false)
    private String etcYn;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;

    @Column(name = "ext_json", columnDefinition = "text")
    private String extJson;
}
