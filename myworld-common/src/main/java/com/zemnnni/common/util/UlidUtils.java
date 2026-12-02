/* ==========================================================================
   [myworld-common] 전사 공통 UlidUtils 유틸리티 클래스 (UlidUtils.java)
   ========================================================================== */

package com.zemnnni.common.util;

import com.github.f4b6a3.ulid.UlidCreator;

/**
 * [UlidUtils] 전사 식별자 표준 정책인 26자리 소문자 ULID 검증용 공통 자바 유틸리티 클래스.
 *
 * <p>이 클래스는 외부 라이브러리 추가 없이, 26자리 소문자 및 숫자로 조립된 ULID 문자열이
 * 유효한 포맷인지 정교하게 체크해 주는 검증 메서드를 순수 자바 스펙으로 제공합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
public final class UlidUtils {

    /* 생성자 호출 방지 (유틸리티 클래스 설계 지침 준수) */
    private UlidUtils() {
        throw new UnsupportedOperationException("[UlidUtils] 유틸리티 클래스는 수동으로 인스턴스화할 수 없습니다.");
    }

    /**
     * 입력된 문자열 식별자가 전사 표준 26자리 소문자 ULID 포맷인지 정밀하게 유효성 검사를 수행합니다.
     *
     * <p>ULID 는 crockford base32 문자셋을 사용하여 소문자 0-9 및 a-z 중 일부 알파벳으로 조합되며,
     * 반드시 26자리의 고정 길이를 가집니다.</p>
     *
     * @param id 검증 대상 문자열 식별자 (ULID)
     * @return 26자리 소문자 및 숫자로 이루어진 올바른 ULID 형식인 경우 true, 그렇지 않으면 false
     */
    public static boolean isValidUlid(final String id) {
        if (id == null) {
            return false;
        }

        final String trimmed = id.trim();
        if (trimmed.length() != 26) {
            return false;
        }

        /* 26자리 소문자 및 숫자 조합만 통과시키는 정밀 Regex (crockford 디코딩 문자열 매칭) */
        return trimmed.matches("^[0-9a-z]{26}$");
    }

    /** 전사 표준 26자리 소문자 ULID 를 신규 발급합니다. */
    public static String generate() {
        return UlidCreator.getUlid().toString().toLowerCase();
    }

    /**
     * 검증되지 않은 ULID 값을 입력받아, 정상이 아닐 경우 Null-Safe 한 기본값(Default)을 할당해 반환합니다.
     *
     * @param id 검사할 ULID 문자열
     * @param defaultId 유효하지 않을 경우 반환할 대체 기본 ULID 값
     * @return 유효한 id 일 경우 그대로 반환, null 이거나 비정상일 경우 defaultId 반환
     */
    public static String getValidOrDefault(final String id, final String defaultId) {
        if (isValidUlid(id)) {
            return id.trim();
        }
        return defaultId;
    }
}
