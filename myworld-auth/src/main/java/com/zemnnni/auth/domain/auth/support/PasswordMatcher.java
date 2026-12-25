package com.zemnnni.auth.domain.auth.support;

import lombok.extern.slf4j.Slf4j;
import org.springframework.security.crypto.password.PasswordEncoder;

/**
 * @작성자 : zemnnni
 * @파일명 : PasswordMatcher
 * @작성일 : 2026-12-25
 * @설명 : 받은 비밀번호와 저장된 비밀번호를 견주는 한 곳(T-87). auth에서 비밀번호를 견주는 자리는 모두 이 함수를 쓴다.
 *        받은 값이나 저장된 값이 없으면(null·빈 값) 항상 거짓이다.
 */
@Slf4j
public final class PasswordMatcher {

    private PasswordMatcher() {
    }

    /* 저장된 비밀번호가 있는 계정인지. 소셜로만 가입한 계정과 탈퇴한 계정은 비밀번호가 없다 */
    public static boolean hasPassword(final String storedPassword) {
        return storedPassword != null && !storedPassword.isEmpty();
    }

    public static boolean matches(final PasswordEncoder passwordEncoder, final String rawPassword, final String storedPassword) {
        if (rawPassword == null || rawPassword.isEmpty() || !hasPassword(storedPassword)) {
            return false;
        }
        try {
            return passwordEncoder.matches(rawPassword, storedPassword);
        } catch (IllegalArgumentException e) {
            /* 저장된 값이 인코더가 읽을 수 없는 꼴이면 맞지 않는 것으로 본다. 값은 로그에 남기지 않는다 */
            log.warn("[PasswordMatcher] 저장된 비밀번호를 읽을 수 없어 맞지 않는 것으로 처리");
            return false;
        }
    }
}
