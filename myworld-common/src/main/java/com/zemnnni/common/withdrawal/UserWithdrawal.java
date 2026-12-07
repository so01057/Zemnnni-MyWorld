/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawal
 * @작성일 : 2026-12-07
 * @설명 : 회원 탈퇴 이벤트의 Redis Stream 계약. auth가 탈퇴를 기록하고 이 스트림에 보내면, 각 서비스가 자기 소비자 그룹으로 읽어 그 회원의 데이터를 지운다 (DM-1)
 */
package com.zemnnni.common.withdrawal;

public final class UserWithdrawal {

    private UserWithdrawal() {
        /* 인스턴스화 방지 */
    }

    public static final String STREAM_KEY = "myworld:events:user-withdrawn";
    public static final String FIELD_USER_ID = "userId";
    public static final String FIELD_WITHDRAWN_AT = "withdrawnAt";
}
