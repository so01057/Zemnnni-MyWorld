/**
 * @작성자 : jaemin.shin
 * @파일명 : AuthConstants
 * @작성일 : 2026-06-02
 * @설명 : 보안 인증 전용 글로벌 전사 상수 관리 클래스
 */
package com.zemnnni.common.constants;

public final class AuthConstants {
    
    private AuthConstants() {
        /* 인스턴스화 방지 */
    }

    public static final String HEADER_USER_ID = "X-User-Id";
    public static final String HEADER_USER_ROLE = "X-User-Role";

    public static final String ROLE_USER  = "ROLE_USER";
    public static final String ROLE_ADMIN = "ROLE_ADMIN";

    /* 통합 로그아웃 전파용 Redis 키 접두사 - auth 서비스가 기록하고 게이트웨이가 매 요청마다 조회 */
    public static final String REDIS_LOGOUT_KEY_PREFIX = "auth:logout:";

    public static String logoutKey(final String userId) {
        return REDIS_LOGOUT_KEY_PREFIX + userId;
    }
}
