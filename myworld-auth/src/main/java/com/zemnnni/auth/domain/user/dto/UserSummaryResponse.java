package com.zemnnni.auth.domain.user.dto;

import lombok.Getter;

/**
 * @작성자 : zemnnni
 * @파일명 : UserSummaryResponse
 * @작성일 : 2026-12-02
 * @설명 : 관리자 계정 관리 화면의 집계(전체·활성·관리자 계정 수). 목록이 페이지 단위가 되면서 화면이 셀 수 없어 서버가 센다 (B-9).
 */
@Getter
public class UserSummaryResponse {

    private final long total;
    private final long active;
    private final long admin;

    public UserSummaryResponse(final long total, final long active, final long admin) {
        this.total = total;
        this.active = active;
        this.admin = admin;
    }
}
