/* ==========================================================================
   [myworld-common] 전사 공통 YnUtils 유틸리티 클래스 (YnUtils.java)
   ========================================================================== */

package com.zemnnni.common.util;

/**
 * [YnUtils] Boolean 배제 정책에 따른 VARCHAR(1) Y/N 값 처리용 전사 공통 자바 유틸리티 클래스.
 *
 * <p>이 클래스는 외부 라이브러리 의존성 없이, 'Y' 및 'N' 문자열의 Null-Safe한 유효성 검증과
 * Boolean 타입과의 상호 변환 처리를 순수 자바 스펙으로 제공합니다.</p>
 *
 * @author jaemin.shin 스타일 연동 모듈
 * @since 2026-06-02
 */
public final class YnUtils {

    public static final String Y = "Y";
    public static final String N = "N";

    /* 생성자 호출 방지 (유틸리티 클래스 설계 지침 준수) */
    private YnUtils() {
        throw new UnsupportedOperationException("[YnUtils] 유틸리티 클래스는 수동으로 인스턴스화할 수 없습니다.");
    }

    /* Y ↔ N 토글 */
    public static String toggle(final String yn) {
        return Y.equals(yn) ? N : Y;
    }

    /**
     * 입력된 문자열 값이 대문자 'Y' 인지 안전하게 판단합니다.
     *
     * @param val 검증 대상 문자열
     * @return 대문자 'Y' 일 경우 true, null 또는 기타 문자일 경우 false
     */
    public static boolean isY(final String val) {
        if (val == null || val.trim().isEmpty()) {
            return false;
        }
        return "Y".equals(val.trim());
    }

    /**
     * 입력된 문자열 값이 대문자 'N' 인지 안전하게 판단합니다.
     *
     * @param val 검증 대상 문자열
     * @return 대문자 'N' 일 경우 true, null 또는 기타 문자일 경우 false
     */
    public static boolean isN(final String val) {
        if (val == null || val.trim().isEmpty()) {
            return false;
        }
        return "N".equals(val.trim());
    }

    /**
     * 자바 Boolean 기본 타입 값을 대응되는 전사 표준 'Y' 또는 'N' 문자열로 변환합니다.
     *
     * @param bool Boolean 상태값
     * @return true 이면 "Y", false 이면 "N"
     */
    public static String toYn(final boolean bool) {
        return bool ? "Y" : "N";
    }

    /**
     * 자바 Boolean 래퍼 객체 값을 대응되는 'Y' 또는 'N' 문자열로 Null-Safe 하게 변환합니다.
     *
     * @param bool Boolean 래퍼 객체 (Null 허용)
     * @return true 이면 "Y", false 이거나 null 이면 "N"
     */
    public static String toYnSafe(final Boolean bool) {
        if (bool == null) {
            return "N";
        }
        return bool ? "Y" : "N";
    }
}
