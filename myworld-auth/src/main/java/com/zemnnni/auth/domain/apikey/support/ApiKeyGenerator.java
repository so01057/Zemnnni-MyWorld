/**
 * @작성자 : zemnnni
 * @파일명 : ApiKeyGenerator
 * @작성일 : 2026-12-30
 * @설명 : 개인 API 키의 원문과 해시(T-159a). 원문은 mwk_ 뒤에 난수 32바이트를 base62로 적은 43자다
 */
package com.zemnnni.auth.domain.apikey.support;

import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.util.HexFormat;

public final class ApiKeyGenerator {

    static final String KEY_START = "mwk_";
    private static final int VISIBLE_PREFIX_LENGTH = 8;
    private static final SecureRandom SECURE_RANDOM = new SecureRandom();
    private static final int RANDOM_BYTES = 32;
    private static final BigInteger BASE = BigInteger.valueOf(62);
    /* 62^43 > 2^256 이라 32바이트는 늘 43자 안에 든다 */
    private static final int ENCODED_LENGTH = 43;

    private ApiKeyGenerator() {
    }

    public static String newRawKey() {
        final byte[] bytes = new byte[RANDOM_BYTES];
        SECURE_RANDOM.nextBytes(bytes);
        return KEY_START + base62(bytes);
    }

    public static String visiblePrefix(final String rawKey) {
        return rawKey.substring(0, VISIBLE_PREFIX_LENGTH);
    }

    public static String hash(final String rawKey) {
        try {
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(rawKey.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 알고리즘을 사용할 수 없습니다.", e);
        }
    }

    /* 앞을 0으로 채워 길이를 고정한다 */
    static String base62(final byte[] bytes) {
        BigInteger rest = new BigInteger(1, bytes);
        final char[] encoded = new char[ENCODED_LENGTH];
        for (int i = ENCODED_LENGTH - 1; i >= 0; i--) {
            final BigInteger[] divided = rest.divideAndRemainder(BASE);
            encoded[i] = digit(divided[1].intValue());
            rest = divided[0];
        }
        return new String(encoded);
    }

    /* 0~9, A~Z, a~z 순서 */
    private static char digit(final int value) {
        if (value < 10) {
            return (char) ('0' + value);
        }
        return (char) (value < 36 ? 'A' + value - 10 : 'a' + value - 36);
    }
}
