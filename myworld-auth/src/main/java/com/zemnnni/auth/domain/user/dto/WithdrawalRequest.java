package com.zemnnni.auth.domain.user.dto;

import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/**
 * @작성자 : zemnnni
 * @파일명 : WithdrawalRequest
 * @작성일 : 2026-12-07
 * @설명 : 본인 탈퇴 요청. 비밀번호가 있는 계정은 password, 모든 계정은 확인 문구(confirmText)를 보낸다 (DM-1)
 */
@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class WithdrawalRequest {

    private String password;
    private String confirmText;
}
