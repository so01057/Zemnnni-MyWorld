package com.zemnnni.common.membership;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

/**
 * @작성자 : zemnnni
 * @파일명 : ServicePropertiesTest
 * @작성일 : 2026-10-24
 * @설명 : SQL에 문자열로 들어가는 멤버십 테이블 이름 설정이 식별자 형식만 허용하는지 검증 (B-7)
 */
class ServicePropertiesTest {

    @Test
    @DisplayName("서비스 접두사가 붙은 테이블 이름은 받고, 등급 테이블은 비워 둘 수 있다")
    void acceptsTableNames() {
        ServiceProperties props = new ServiceProperties();
        props.setMemberTable("pl_service_member");
        props.setPolicyTable("pl_access_policy");
        props.setGradeTable("");

        assertThat(props.getMemberTable()).isEqualTo("pl_service_member");
        assertThat(props.getGradeTable()).isEmpty();
    }

    @Test
    @DisplayName("SQL 조각이 섞인 값은 기동 시 거부한다")
    void rejectsSqlFragments() {
        ServiceProperties props = new ServiceProperties();

        assertThatThrownBy(() -> props.setPolicyTable("pl_access_policy; DROP TABLE users"))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("policy-table");
        assertThatThrownBy(() -> props.setMemberTable("Users"))
                .isInstanceOf(IllegalArgumentException.class);
    }
}
