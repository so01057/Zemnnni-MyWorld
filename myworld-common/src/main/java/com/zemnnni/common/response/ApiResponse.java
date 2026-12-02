/**
 * @작성자 : jaemin.shin
 * @파일명 : ApiResponse
 * @작성일 : 2026-06-02
 * @설명 : 성공 응답 전용 래퍼({ "data": … }). 실패는 ApiResponse가 아니라 ProblemDetail(공통 예외 핸들러)로 내린다.
 */
package com.zemnnni.common.response;

import lombok.Getter;

@Getter
public class ApiResponse<T> {

    /**
     * 호환용(이번 릴리스 한정). 배포 순서와 관계없이 아직 json.success로 성공을 판단하는 이전 프론트가 동작하도록 남긴다.
     * 프론트 전환이 모두 배포되면 제거한다(MIGRATION_PLAN A-3b).
     */
    @Deprecated
    private final boolean success = true;

    private final T data;

    private ApiResponse(final T data) {
        this.data = data;
    }

    public static <T> ApiResponse<T> success(final T data) {
        return new ApiResponse<>(data);
    }
}
