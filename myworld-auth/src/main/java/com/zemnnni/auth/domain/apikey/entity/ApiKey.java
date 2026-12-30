/**
 * @작성자 : zemnnni
 * @파일명 : ApiKey
 * @작성일 : 2026-12-30
 * @설명 : 계정의 개인 API 키(T-159a). 원문은 저장하지 않고 SHA-256 해시와 앞 8자만 둔다
 */
package com.zemnnni.auth.domain.apikey.entity;

import com.zemnnni.common.model.BaseEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;
import lombok.experimental.SuperBuilder;

import java.time.LocalDateTime;
import java.util.List;

@Entity
@Table(name = "auth_api_key")
@Getter
@Setter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
public class ApiKey extends BaseEntity {

    private static final String SCOPE_SEPARATOR = ",";

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "user_id", nullable = false, length = 26)
    private String userId;

    @Column(nullable = false, length = 40)
    private String name;

    @Column(name = "key_hash", nullable = false, length = 64, unique = true)
    private String keyHash;

    @Column(name = "key_prefix", nullable = false, length = 8)
    private String keyPrefix;

    @Column(nullable = false, length = 200)
    private String scopes; /* 쉼표로 이은 글 */

    @Column(name = "last_used_dt")
    private LocalDateTime lastUsedDt;

    @Column(name = "revoked_dt")
    private LocalDateTime revokedDt; /* 살아 있는 키는 null */

    @Column(name = "notified_dt")
    private LocalDateTime notifiedDt; /* 만들어졌다는 알림을 보낸 시각. 아직 보내지 못했으면 null */

    public static String joinScopes(final List<String> scopes) {
        return String.join(SCOPE_SEPARATOR, scopes);
    }

    public List<String> scopeList() {
        return List.of(scopes.split(SCOPE_SEPARATOR));
    }
}
