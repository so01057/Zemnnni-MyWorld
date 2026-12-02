package com.zemnnni.portfolio.domain.code.entity;

import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.Id;
import jakarta.persistence.Table;
import lombok.*;

@Entity
@Table(name = "pf_code_group")
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class CodeGroup {

    @Id
    @Column(length = 26)
    private String id;

    @Column(name = "group_code", length = 50, nullable = false, unique = true)
    private String groupCode;

    @Column(name = "group_name", length = 100, nullable = false)
    private String groupName;

    @Column(name = "use_yn", length = 1, nullable = false)
    private String useYn;
}
