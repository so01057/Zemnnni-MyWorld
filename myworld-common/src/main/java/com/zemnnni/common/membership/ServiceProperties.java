package com.zemnnni.common.membership;

import org.springframework.boot.context.properties.ConfigurationProperties;

/**
 * 서비스별 멤버십 설정 프로퍼티.
 *
 * application.yml 에서 myworld.service.* 를 통해 각 서비스가 설정한다.
 *
 * 예시:
 *   myworld:
 *     service:
 *       code: PORTFOLIO
 *       member-table: pf_service_member
 *       policy-table: pf_access_policy
 */
@ConfigurationProperties(prefix = "myworld.service")
public class ServiceProperties {

    /* 서비스 식별 코드 (이 값이 있어야 멤버십 자동 설정이 활성화됨) */
    private String code;

    /* 서비스 정회원 테이블명 */
    private String memberTable = "service_member";

    /* 접근 정책 테이블명 */
    private String policyTable = "access_policy";

    /* 서비스 등급 마스터 테이블명 */
    private String gradeTable = "";

    /* 정책 캐시 TTL (초 단위, 기본 30초) */
    private int cacheTtlSeconds = 30;

    /* 정책 매칭 실패 시 기본 접근 레벨 */
    private AccessLevel defaultLevel = AccessLevel.AUTHENTICATED;

    public String getCode() { return code; }
    public void setCode(String code) { this.code = code; }

    public String getMemberTable() { return memberTable; }
    public void setMemberTable(String memberTable) { this.memberTable = requireTableName(memberTable, "member-table"); }

    public String getPolicyTable() { return policyTable; }
    public void setPolicyTable(String policyTable) { this.policyTable = requireTableName(policyTable, "policy-table"); }

    public String getGradeTable() { return gradeTable; }
    public void setGradeTable(String gradeTable) {
        this.gradeTable = (gradeTable == null || gradeTable.isBlank()) ? "" : requireTableName(gradeTable, "grade-table");
    }

    /* 테이블 이름은 SQL에 문자열로 들어가므로(바인딩 불가) 소문자·숫자·밑줄 식별자만 허용한다. 잘못된 설정이면 기동을 멈춘다 */
    static String requireTableName(final String value, final String property) {
        if (value == null || !value.matches("[a-z_][a-z0-9_]{0,62}")) {
            throw new IllegalArgumentException("myworld.service." + property + " 값이 테이블 이름 형식이 아닙니다: " + value);
        }
        return value;
    }

    public int getCacheTtlSeconds() { return cacheTtlSeconds; }
    public void setCacheTtlSeconds(int cacheTtlSeconds) { this.cacheTtlSeconds = cacheTtlSeconds; }

    public AccessLevel getDefaultLevel() { return defaultLevel; }
    public void setDefaultLevel(AccessLevel defaultLevel) { this.defaultLevel = defaultLevel; }
}
