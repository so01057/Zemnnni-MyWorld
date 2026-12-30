/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyCreateRequest
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키 만들기 요청(T-159a). password는 지금 비밀번호이고 견주는 데만 쓴다(T-159g). 로그와 답에 남기지 않는다
 */
package com.zemnnni.auth.domain.apikey.dto;

import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

import java.util.List;

@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class ApiKeyCreateRequest {

    private String name;
    private List<String> scopes;
    private String password;
}
