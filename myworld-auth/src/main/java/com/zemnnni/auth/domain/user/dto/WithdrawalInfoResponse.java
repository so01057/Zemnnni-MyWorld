package com.zemnnni.auth.domain.user.dto;

import lombok.Getter;

import java.util.List;

/**
 * @작성자 : zemnnni
 * @파일명 : WithdrawalInfoResponse
 * @작성일 : 2026-12-07
 * @설명 : 본인 탈퇴 화면이 그릴 내용. 비밀번호 입력이 필요한지, 확인 문구, 탈퇴하면 사라지는 것 목록을 서버가 정한다 (DM-1)
 */
@Getter
public class WithdrawalInfoResponse {

    private final boolean passwordRequired;
    private final String confirmText;
    private final List<String> consequences;

    public WithdrawalInfoResponse(final boolean passwordRequired, final String confirmText, final List<String> consequences) {
        this.passwordRequired = passwordRequired;
        this.confirmText = confirmText;
        this.consequences = consequences;
    }
}
