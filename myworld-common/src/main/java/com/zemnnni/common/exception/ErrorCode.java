package com.zemnnni.common.exception;

import org.springframework.http.HttpStatus;

/**
 * @작성자 : zemnnni
 * @파일명 : ErrorCode
 * @작성일 : 2026-10-24
 * @설명 : 에러 코드 계약. 서비스별 enum(AuthErrorCode, PlanErrorCode …)과 공통 CommonErrorCode가 구현한다. 코드값은 {서비스접두어}{3자리}로 유일하며, 한 번 배포한 코드의 의미는 바꾸지 않는다. 사용자 문구는 messages.properties의 getMessageKey() 키에만 둔다.
 */
public interface ErrorCode {

    HttpStatus getStatus();

    String getCode();

    String getMessageKey();
}
