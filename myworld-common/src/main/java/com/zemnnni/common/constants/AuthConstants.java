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

    /* 개인 API 키를 싣는 요청 헤더. 게이트웨이가 읽고 뒤 서비스로는 넘기지 않는다 */
    public static final String API_KEY_HEADER = "X-Api-Key";

    public static final String ROLE_USER  = "ROLE_USER";
    public static final String ROLE_ADMIN = "ROLE_ADMIN";

    /* 통합 로그아웃 전파용 Redis 키 접두사 - auth 서비스가 기록하고 게이트웨이가 매 요청마다 조회 */
    public static final String REDIS_LOGOUT_KEY_PREFIX = "auth:logout:";

    public static String logoutKey(final String userId) {
        return REDIS_LOGOUT_KEY_PREFIX + userId;
    }

    /* 살아 있는 개인 API 키. 뒤에 키 원문의 SHA-256 hex가 붙는다. auth가 쓰고 게이트웨이가 읽는다 */
    public static final String REDIS_API_KEY_PREFIX = "auth:apikey:";

    /* 개인 API 키를 마지막으로 쓴 시각(epoch 밀리초). 뒤에 키 id가 붙는다. 게이트웨이가 쓰고 auth가 읽어 DB에 옮긴다 */
    public static final String REDIS_API_KEY_USED_PREFIX = "auth:apikey:used:";

    public static String apiKeyKey(final String keyHash) {
        return REDIS_API_KEY_PREFIX + keyHash;
    }

    public static String apiKeyUsedKey(final String keyId) {
        return REDIS_API_KEY_USED_PREFIX + keyId;
    }
}
