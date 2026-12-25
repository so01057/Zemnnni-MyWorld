/**
 * @작성자 : zemnnni
 * @파일명 : RefreshTokenReusedException
 * @작성일 : 2026-12-25
 * @설명 : 갱신으로 바뀐 리프레시 토큰이 유예가 지난 뒤 다시 들어왔을 때 던진다(401 AUTH006).
 *        갱신 트랜잭션은 이 예외로 되돌리지 않는다(noRollbackFor). 같은 트랜잭션에서 끊은 것이 그대로 커밋된다.
 */
package com.zemnnni.auth.domain.auth.support;

import com.zemnnni.auth.global.exception.AuthErrorCode;
import com.zemnnni.common.exception.ZemnnniException;

public class RefreshTokenReusedException extends ZemnnniException {

    public RefreshTokenReusedException() {
        super(AuthErrorCode.REFRESH_TOKEN_REUSED);
    }
}
