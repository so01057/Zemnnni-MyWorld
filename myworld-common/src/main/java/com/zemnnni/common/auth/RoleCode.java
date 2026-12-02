/* ==========================================================================
   [myworld-common] 전사 공통 회원 권한 코드 열거형 (RoleCode.java)
   ========================================================================== */

package com.zemnnni.common.auth;

public enum RoleCode {

    /* 인증서버 전역 역할 — 인증서버 자체 기능 접근 제어만 담당.
       서비스별 등급/권한은 각 서비스 DB(service_member.grade)로 관리한다. */
    USER("USER", "ROLE_USER", 1),
    ADMIN("ADMIN", "ROLE_ADMIN", 2);

    private final String value;
    private final String dbName;  /* Spring Security 'ROLE_' 접두사 포함 DB 저장명 */
    private final int priority;   /* 권한 우선순위: ADMIN(2) > USER(1) */

    RoleCode(String value, String dbName, int priority) {
        this.value    = value;
        this.dbName   = dbName;
        this.priority = priority;
    }

    /* 순수 권한명 (USER, ADMIN) */
    public String value() { return value; }

    /* DB 저장명 (ROLE_USER, ROLE_ADMIN) */
    public String dbName() { return dbName; }

    /* 권한 우선순위 정수 */
    public int priority() { return priority; }

    /* DB 저장명(ROLE_ADMIN)에서 순수 권한명(ADMIN)으로. 접두사가 없으면 그대로 */
    public static String stripPrefix(String roleName) {
        if (roleName == null) return null;
        return roleName.startsWith("ROLE_") ? roleName.substring("ROLE_".length()) : roleName;
    }

    /* 역할명으로 우선순위 반환 — 없으면 0 */
    public static int priorityOf(String roleName) {
        if (roleName == null) return 0;
        for (RoleCode rc : values()) {
            if (rc.value.equalsIgnoreCase(roleName)) return rc.priority;
        }
        return 0;
    }

    /* 'ROLE_ADMIN' / 'ADMIN' 양쪽 형식 모두 허용하는 관리자 판별 */
    public static boolean isAdmin(String role) {
        if (role == null) return false;
        String stripped = role.toUpperCase().replace("ROLE_", "");
        return ADMIN.value.equalsIgnoreCase(stripped);
    }

    /* 허용된 역할명인지 검증 (changeRole 입력값 검사용) */
    public static boolean isValid(String roleName) {
        if (roleName == null) return false;
        String upper = roleName.trim().toUpperCase().replace("ROLE_", "");
        for (RoleCode rc : values()) {
            if (rc.value.equalsIgnoreCase(upper)) return true;
        }
        return false;
    }
}
