/**
 * @작성자 : zemnnni
 * @파일명 : UserWithdrawalHandler
 * @작성일 : 2026-12-07
 * @설명 : 탈퇴한 회원의 서비스 데이터를 지우는 처리기. 같은 회원으로 여러 번 불려도 결과가 같아야 한다(실패하면 다시 전달된다)
 */
package com.zemnnni.common.withdrawal;

public interface UserWithdrawalHandler {

    void onUserWithdrawn(String userId);
}
