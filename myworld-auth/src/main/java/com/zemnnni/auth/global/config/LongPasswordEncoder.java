package com.zemnnni.auth.global.config;

import org.springframework.security.crypto.bcrypt.BCrypt;
import org.springframework.security.crypto.factory.PasswordEncoderFactories;
import org.springframework.security.crypto.password.PasswordEncoder;

import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/**
 * @작성자 : zemnnni
 * @파일명 : LongPasswordEncoder
 * @작성일 : 2026-12-29
 * @설명 : Spring Security의 기본 인코더에 긴 비밀번호의 저장만 더한다. 기본 인코더는 72바이트를 넘는 비밀번호를 새로 저장하지 않으므로,
 *        가입에서 받는 길이(200자)를 그대로 쓰게 넘는 값은 여기서 같은 bcrypt 꼴로 만든다. 견주기는 기본 인코더가 한다.
 */
public final class LongPasswordEncoder implements PasswordEncoder {

    /* bcrypt가 쓰는 길이. 이 뒤의 바이트는 결과에 들어가지 않는다 */
    private static final int BCRYPT_MAX_BYTES = 72;
    private static final String BCRYPT_PREFIX = "{bcrypt}";

    private final PasswordEncoder delegate = PasswordEncoderFactories.createDelegatingPasswordEncoder();

    @Override
    public String encode(final CharSequence rawPassword) {
        if (rawPassword != null) {
            byte[] password = rawPassword.toString().getBytes(StandardCharsets.UTF_8);
            if (password.length > BCRYPT_MAX_BYTES) {
                return BCRYPT_PREFIX + BCrypt.hashpw(Arrays.copyOf(password, BCRYPT_MAX_BYTES), BCrypt.gensalt());
            }
        }
        return delegate.encode(rawPassword);
    }

    @Override
    public boolean matches(final CharSequence rawPassword, final String encodedPassword) {
        return delegate.matches(rawPassword, encodedPassword);
    }

    @Override
    public boolean upgradeEncoding(final String encodedPassword) {
        return delegate.upgradeEncoding(encodedPassword);
    }
}
