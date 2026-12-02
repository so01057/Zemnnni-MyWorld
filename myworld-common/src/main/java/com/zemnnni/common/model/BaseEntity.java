/**
 * @작성자 : zemnnni
 * @파일명 : BaseEntity
 * @작성일 : 2026-10-24
 * @설명 : 감사 컬럼(등록자·등록일시·수정자·수정일시)을 가진 JPA 엔티티의 공통 부모.
 *        값은 Spring Data JPA Auditing이 저장 시점에 채운다(사용자: AuthUserAuditorAware, 시각: Clock).
 *        서비스 코드에서 직접 세팅하지 않는다.
 *
 *        Persistable: PK(ULID)를 미리 넣어 만드는 엔티티는 Spring Data가 id만 보고 "기존 엔티티"로 판단해 merge한다.
 *        merge는 감사 값을 사본에만 채워, 저장 직후 원래 객체로 응답을 만들면 등록자·등록일시가 비게 된다.
 *        그래서 DB에서 읽었거나 저장된 적이 없는 객체를 "새 엔티티"로 보고 persist하게 한다.
 */
package com.zemnnni.common.model;

import com.fasterxml.jackson.annotation.JsonIgnore;
import jakarta.persistence.Column;
import jakarta.persistence.EntityListeners;
import jakarta.persistence.MappedSuperclass;
import jakarta.persistence.PostLoad;
import jakarta.persistence.PostPersist;
import jakarta.persistence.Transient;
import lombok.AccessLevel;
import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.experimental.SuperBuilder;
import org.springframework.data.annotation.CreatedBy;
import org.springframework.data.annotation.CreatedDate;
import org.springframework.data.annotation.LastModifiedBy;
import org.springframework.data.annotation.LastModifiedDate;
import org.springframework.data.domain.Persistable;
import org.springframework.data.jpa.domain.support.AuditingEntityListener;

import java.time.LocalDateTime;

@Getter
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
@MappedSuperclass
@EntityListeners(AuditingEntityListener.class)
public abstract class BaseEntity implements Persistable<String> {

    @CreatedBy
    @Column(name = "creator", length = 50, updatable = false)
    private String creator;              /* 등록자 ID */

    @CreatedDate
    @Column(name = "create_dt", updatable = false)
    private LocalDateTime createDt;      /* 등록일시 */

    @LastModifiedBy
    @Column(name = "modifier", length = 50)
    private String modifier;             /* 수정자 ID */

    @LastModifiedDate
    @Column(name = "modify_dt")
    private LocalDateTime modifyDt;      /* 수정일시 */

    /* DB에서 읽었거나 저장을 마친 객체면 true(컬럼 아님) */
    @Transient
    @Getter(AccessLevel.NONE)
    private transient boolean persisted;

    @Override
    @JsonIgnore
    public boolean isNew() {
        return !persisted;
    }

    @PostLoad
    @PostPersist
    void markPersisted() {
        this.persisted = true;
    }
}
